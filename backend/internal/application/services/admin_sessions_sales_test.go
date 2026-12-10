package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/sale"
)

func TestAdminCreationAuthenticationAndDuplicate(t *testing.T) {
	f := newFixture()
	svc := NewAdminService(memoryAdminRepo{f.db})
	created, err := svc.CreateInitial(context.Background(), CreateAdminInput{Username: "owner", Password: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	stored := f.db.admins[admin.ID(created.ID)]
	if string(stored.PasswordHash()) == "secret" || bcrypt.CompareHashAndPassword(stored.PasswordHash(), []byte("secret")) != nil {
		t.Fatal("password was not stored as a bcrypt hash")
	}
	if _, err = svc.Authenticate(context.Background(), AdminCredentials{Username: "owner", Password: "wrong"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("invalid password error=%v", err)
	}
	if _, err = svc.Authenticate(context.Background(), AdminCredentials{Username: "unknown", Password: "wrong"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user error=%v", err)
	}
	if _, err = svc.CreateInitial(context.Background(), CreateAdminInput{Username: "second", Password: "secret"}); !errors.Is(err, ErrAdminAlreadyExists) {
		t.Fatalf("duplicate admin error=%v", err)
	}
}

func TestSessionCreateValidateExpireAndClose(t *testing.T) {
	f := newFixture()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	svc := NewSessionService(memorySessionRepo{f.db})
	svc.now = func() time.Time { return now }
	created, err := svc.Create(context.Background(), "admin-id")
	if err != nil {
		t.Fatal(err)
	}
	if created.Token == created.CSRFToken || len(f.db.sessions) != 1 {
		t.Fatal("session and CSRF credentials must be distinct and saved")
	}
	for hash := range f.db.sessions {
		if hash == created.Token || hash == created.CSRFToken {
			t.Fatal("raw credential persisted")
		}
	}
	valid, err := svc.Validate(context.Background(), created.Token)
	if err != nil || valid.AdminID != "admin-id" || valid.CSRFToken != created.CSRFToken {
		t.Fatalf("validation=%+v, %v", valid, err)
	}
	if err = svc.Close(context.Background(), created.Token); err != nil || len(f.db.sessions) != 0 {
		t.Fatalf("close: %v", err)
	}
	if _, err = svc.Validate(context.Background(), created.Token); !errors.Is(err, ErrInvalidSession) {
		t.Fatalf("closed session error=%v", err)
	}
	expired, err := svc.Create(context.Background(), "admin-id")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(admin.SessionLifetime)
	if _, err = svc.Validate(context.Background(), expired.Token); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expired session error=%v", err)
	}
}

func TestCompleteOrderCreatesSaleAtomically(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "prod-1", "Cuaderno", 125, 5)
	created, err := f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 2))
	if err != nil {
		t.Fatal(err)
	}
	completion := NewOrderCompletionService(memoryOrderRepo{f.db}, memorySaleRepo{f.db}, &memoryTransactor{db: f.db})
	completed, err := completion.CompleteOrder(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != string(order.Completed) || len(f.db.sales) != 1 {
		t.Fatalf("result=%+v sales=%d", completed, len(f.db.sales))
	}
	if _, err = completion.CompleteOrder(context.Background(), created.ID); !errors.Is(err, order.ErrInvalidTransition) {
		t.Fatalf("repeat completion error=%v", err)
	}
	sales := NewSalesService(memorySaleRepo{f.db})
	listed, err := sales.ListSales(context.Background())
	if err != nil || len(listed) != 1 {
		t.Fatalf("sales=%v, %v", listed, err)
	}
	got, err := sales.GetSale(context.Background(), listed[0].ID)
	if err != nil || got.TotalCents != 250 || got.Items[0].UnitPriceCents != 125 {
		t.Fatalf("sale=%+v, %v", got, err)
	}
}

func TestCompleteOrderRejectsCancelledAndRollsBackSaleFailure(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "prod-1", "Lapicero", 50, 4)
	created, err := f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 1))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.orders.CancelOrder(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	completion := NewOrderCompletionService(memoryOrderRepo{f.db}, memorySaleRepo{f.db}, &memoryTransactor{db: f.db})
	if _, err = completion.CompleteOrder(context.Background(), created.ID); !errors.Is(err, order.ErrInvalidTransition) {
		t.Fatalf("cancelled completion error=%v", err)
	}
	created, err = f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 1))
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("sale write failure")
	f.db.failSaleCreate = failure
	if _, err = completion.CompleteOrder(context.Background(), created.ID); !errors.Is(err, failure) {
		t.Fatalf("sale failure=%v", err)
	}
	stored := f.db.orders[order.ID(created.ID)]
	if stored.Status() != order.Pending {
		t.Fatalf("order state after rollback=%s", stored.Status())
	}
}

func TestDuplicateSalePersistsAsSpecificError(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "prod-1", "Goma", 40, 2)
	created, err := f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 1))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = NewOrderCompletionService(memoryOrderRepo{f.db}, memorySaleRepo{f.db}, &memoryTransactor{db: f.db}).CompleteOrder(context.Background(), created.ID)
	for _, v := range f.db.sales {
		if err := (memorySaleRepo{f.db}).Create(context.Background(), v); !errors.Is(err, sale.ErrDuplicateSale) {
			t.Fatalf("duplicate sale error=%v", err)
		}
	}
}
