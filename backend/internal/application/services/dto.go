package services

import (
	"errors"
	"time"

	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
	"sistemaecommerce/backend/internal/domain/sale"
)

var (
	ErrProductNotFound   = errors.New("producto no encontrado")
	ErrInventoryNotFound = errors.New("inventario no encontrado para el producto")
	ErrOrderNotFound     = errors.New("pedido no encontrado")
	ErrInvalidInput      = errors.New("datos de entrada inválidos")
	ErrConflict          = ports.ErrConflict

	ErrProductUnavailable = product.ErrProductUnavailable
	ErrInsufficientStock  = inventory.ErrInsufficientStock
	ErrInvalidTransition  = order.ErrInvalidTransition
	ErrAdminNotFound      = errors.New("administrador no encontrado")
	ErrAdminAlreadyExists = admin.ErrAdminAlreadyExists
	ErrInvalidCredentials = errors.New("credenciales inválidas")
	ErrInvalidSession     = admin.ErrInvalidSession
	ErrSessionExpired     = admin.ErrSessionExpired
	ErrSaleNotFound       = errors.New("venta no encontrada")
	ErrSaleDuplicate      = sale.ErrDuplicateSale
)

type CreateAdminInput struct{ Username, Password string }
type AdminCredentials struct{ Username, Password string }
type AdminDTO struct {
	ID, Username string
	Active       bool
}
type SessionDTO struct {
	Token, CSRFToken string
	ExpiresAt        time.Time
}
type ValidatedSessionDTO struct {
	AdminID   string
	CSRFToken string
	ExpiresAt time.Time
}
type SaleLineDTO struct {
	ProductID, Description                   string
	Quantity, UnitPriceCents, LineTotalCents int64
}
type SaleDTO struct {
	ID, OrderID string
	Items       []SaleLineDTO
	TotalCents  int64
	SoldAt      time.Time
}

func adminDTO(v admin.Admin) AdminDTO {
	return AdminDTO{ID: string(v.ID()), Username: v.Username(), Active: v.Active()}
}
func saleDTO(v sale.Sale) SaleDTO {
	items := v.Items()
	lines := make([]SaleLineDTO, 0, len(items))
	for _, i := range items {
		lines = append(lines, SaleLineDTO{ProductID: string(i.ProductID()), Description: i.Description(), Quantity: i.Quantity(), UnitPriceCents: i.UnitPriceCents(), LineTotalCents: i.LineTotalCents()})
	}
	return SaleDTO{ID: string(v.ID()), OrderID: string(v.OrderID()), Items: lines, TotalCents: v.TotalCents(), SoldAt: v.SoldAt()}
}

type ProductFilter struct {
	Search     string
	Offset     int
	Limit      int
	ActiveOnly bool
}

type CreateProductInput struct {
	Name         string
	Description  string
	PriceCents   int64
	InitialStock int64
}

type UpdateProductInput struct {
	ID          string
	Name        string
	Description string
	PriceCents  int64
}

type ProductDTO struct {
	ID          string
	Name        string
	Description string
	PriceCents  int64
	Active      bool
}

type InventoryDTO struct {
	ProductID string
	Stock     int64
}

type CustomerInput struct {
	Name  string
	Phone string
	Email string
}

type OrderLineInput struct {
	ProductID string
	Quantity  int64
}

type CreateOrderInput struct {
	Customer       CustomerInput
	DeliveryMethod string
	Items          []OrderLineInput
}

type OrderLineDTO struct {
	ProductID      string
	Description    string
	Quantity       int64
	UnitPriceCents int64
	LineTotalCents int64
}

type OrderDTO struct {
	ID          string
	Customer    CustomerInput
	Delivery    string
	Status      string
	Items       []OrderLineDTO
	TotalCents  int64
	CreatedAt   time.Time
	CompletedAt *time.Time
	CancelledAt *time.Time
}

func productDTO(value product.Product) ProductDTO {
	return ProductDTO{
		ID: string(value.ID()), Name: value.Name(), Description: value.Description(),
		PriceCents: value.PriceCents(), Active: value.Active(),
	}
}

func inventoryDTO(value inventory.InventoryItem) InventoryDTO {
	return InventoryDTO{ProductID: string(value.ProductID()), Stock: value.Stock()}
}

func orderDTO(value order.Order) OrderDTO {
	customer := value.Customer()
	items := value.Items()
	lines := make([]OrderLineDTO, 0, len(items))
	for _, item := range items {
		lines = append(lines, OrderLineDTO{
			ProductID: string(item.ProductID()), Description: item.Description(),
			Quantity: item.Quantity(), UnitPriceCents: item.UnitPriceCents(),
			LineTotalCents: item.LineTotalCents(),
		})
	}
	completedAt, hasCompleted := value.CompletedAt()
	cancelledAt, hasCancelled := value.CancelledAt()
	dto := OrderDTO{
		ID:       string(value.ID()),
		Customer: CustomerInput{Name: customer.Name(), Phone: customer.Phone(), Email: customer.Email()},
		Delivery: string(value.Delivery().Method()), Status: string(value.Status()), Items: lines,
		TotalCents: value.TotalCents(), CreatedAt: value.CreatedAt(),
	}
	if hasCompleted {
		dto.CompletedAt = &completedAt
	}
	if hasCancelled {
		dto.CancelledAt = &cancelledAt
	}
	return dto
}
