package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"

	"sistemaecommerce/backend/internal/application/identity"
	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/sale"
)

type AdminService struct {
	admins ports.AdminRepository
	now    func() time.Time
}

func NewAdminService(admins ports.AdminRepository) *AdminService {
	return &AdminService{admins: admins, now: time.Now}
}

func (s *AdminService) CreateInitial(ctx context.Context, input CreateAdminInput) (AdminDTO, error) {
	if input.Username == "" || input.Password == "" {
		return AdminDTO{}, fmt.Errorf("%w: usuario y contraseña requeridos", ErrInvalidInput)
	}
	id, err := identity.NewUUID()
	if err != nil {
		return AdminDTO{}, fmt.Errorf("generate admin ID: %w", err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return AdminDTO{}, fmt.Errorf("hash admin password: %w", err)
	}
	value, err := admin.NewAdmin(admin.ID(id), input.Username, hash)
	if err != nil {
		return AdminDTO{}, fmt.Errorf("validate admin: %w", err)
	}
	if err = s.admins.CreateInitial(ctx, value); err != nil {
		return AdminDTO{}, fmt.Errorf("create initial admin: %w", err)
	}
	return adminDTO(value), nil
}
func (s *AdminService) GetByUsername(ctx context.Context, username string) (AdminDTO, error) {
	v, err := s.admins.FindByUsername(ctx, username)
	if err != nil {
		return AdminDTO{}, fmt.Errorf("find admin: %w", mapNotFound(err, ErrAdminNotFound))
	}
	return adminDTO(v), nil
}
func (s *AdminService) Authenticate(ctx context.Context, input AdminCredentials) (AdminDTO, error) {
	v, err := s.admins.FindByUsername(ctx, input.Username)
	if errors.Is(err, ports.ErrNotFound) || (err == nil && (!v.Active() || bcrypt.CompareHashAndPassword(v.PasswordHash(), []byte(input.Password)) != nil)) {
		return AdminDTO{}, ErrInvalidCredentials
	}
	if err != nil {
		return AdminDTO{}, fmt.Errorf("authenticate admin: %w", err)
	}
	return adminDTO(v), nil
}

type SessionService struct {
	sessions ports.SessionRepository
	now      func() time.Time
}

func NewSessionService(sessions ports.SessionRepository) *SessionService {
	return &SessionService{sessions: sessions, now: time.Now}
}

func (s *SessionService) Create(ctx context.Context, adminID string) (SessionDTO, error) {
	token, err := secureToken()
	if err != nil {
		return SessionDTO{}, fmt.Errorf("generate session token: %w", err)
	}
	csrf, err := secureToken()
	if err != nil {
		return SessionDTO{}, fmt.Errorf("generate CSRF token: %w", err)
	}
	id := identitySessionHash(token)
	created := s.now().UTC()
	v, err := admin.NewSession(id, admin.ID(adminID), csrf, created)
	if err != nil {
		return SessionDTO{}, fmt.Errorf("create session: %w", err)
	}
	if err = s.sessions.Save(ctx, v); err != nil {
		return SessionDTO{}, fmt.Errorf("persist session: %w", err)
	}
	return SessionDTO{Token: token, CSRFToken: csrf, ExpiresAt: v.ExpiresAt()}, nil
}
func (s *SessionService) Validate(ctx context.Context, token string) (ValidatedSessionDTO, error) {
	if token == "" {
		return ValidatedSessionDTO{}, ErrInvalidSession
	}
	v, err := s.sessions.FindByHash(ctx, identitySessionHash(token))
	if errors.Is(err, ports.ErrNotFound) {
		return ValidatedSessionDTO{}, ErrInvalidSession
	}
	if err != nil {
		return ValidatedSessionDTO{}, fmt.Errorf("load session: %w", err)
	}
	if err = v.EnsureActiveAt(s.now().UTC()); err != nil {
		return ValidatedSessionDTO{}, fmt.Errorf("validate session: %w", err)
	}
	return ValidatedSessionDTO{AdminID: string(v.AdminID()), CSRFToken: v.CSRFToken(), ExpiresAt: v.ExpiresAt()}, nil
}
func (s *SessionService) Close(ctx context.Context, token string) error {
	if token == "" {
		return ErrInvalidSession
	}
	err := s.sessions.DeleteByHash(ctx, identitySessionHash(token))
	if errors.Is(err, ports.ErrNotFound) {
		return ErrInvalidSession
	}
	if err != nil {
		return fmt.Errorf("close session: %w", err)
	}
	return nil
}
func (s *SessionService) DeleteExpired(ctx context.Context) error {
	if err := s.sessions.DeleteExpired(ctx, s.now().UTC()); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}

func secureToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
func identitySessionHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

type OrderCompletionService struct {
	orders ports.OrderRepository
	sales  ports.SaleRepository
	tx     ports.Transactor
	now    func() time.Time
}

func NewOrderCompletionService(orders ports.OrderRepository, sales ports.SaleRepository, tx ports.Transactor) *OrderCompletionService {
	return &OrderCompletionService{orders: orders, sales: sales, tx: tx, now: time.Now}
}
func (s *OrderCompletionService) CompleteOrder(ctx context.Context, id string) (OrderDTO, error) {
	saleID, err := identity.NewUUID()
	if err != nil {
		return OrderDTO{}, fmt.Errorf("generate sale ID: %w", err)
	}
	completedAt := s.now().UTC()
	err = s.tx.WithinTransaction(ctx, func(repos ports.TransactionRepositories) error {
		current, err := repos.Orders.FindByID(ctx, order.ID(id))
		if err != nil {
			return fmt.Errorf("load order for completion: %w", mapNotFound(err, ErrOrderNotFound))
		}
		if err = current.Complete(completedAt); err != nil {
			return fmt.Errorf("complete order: %w", err)
		}
		value, err := sale.NewFromCompletedOrder(sale.ID(saleID), current, completedAt)
		if err != nil {
			return fmt.Errorf("build sale: %w", err)
		}
		if err = repos.Orders.Transition(ctx, order.Pending, current); err != nil {
			return fmt.Errorf("persist order completion: %w", err)
		}
		if err = repos.Sales.Create(ctx, value); err != nil {
			return fmt.Errorf("create sale: %w", err)
		}
		return nil
	})
	if err != nil {
		return OrderDTO{}, fmt.Errorf("complete order transaction: %w", err)
	}
	v, err := s.orders.FindByID(ctx, order.ID(id))
	if err != nil {
		return OrderDTO{}, fmt.Errorf("load completed order: %w", mapNotFound(err, ErrOrderNotFound))
	}
	return orderDTO(v), nil
}

type SalesService struct{ sales ports.SaleRepository }

func NewSalesService(sales ports.SaleRepository) *SalesService { return &SalesService{sales: sales} }
func (s *SalesService) GetSale(ctx context.Context, id string) (SaleDTO, error) {
	v, err := s.sales.FindByID(ctx, sale.ID(id))
	if err != nil {
		return SaleDTO{}, fmt.Errorf("find sale: %w", mapNotFound(err, ErrSaleNotFound))
	}
	return saleDTO(v), nil
}
func (s *SalesService) ListSales(ctx context.Context) ([]SaleDTO, error) {
	values, err := s.sales.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sales: %w", err)
	}
	out := make([]SaleDTO, 0, len(values))
	for _, v := range values {
		out = append(out, saleDTO(v))
	}
	return out, nil
}
