package order

import (
	"errors"
	"math"
	"testing"
	"time"

	"sistemaecommerce/backend/internal/domain/product"
)

func validCustomer(t *testing.T) CustomerInfo {
	t.Helper()
	value, err := NewCustomerInfo(" Ana Pérez ", "0991234567", "ana@example.com")
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func validDelivery(t *testing.T) DeliveryInfo {
	t.Helper()
	value, err := NewDeliveryInfo(Pickup)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func newItem(t *testing.T, id product.ID, description string, quantity, price int64) OrderItem {
	t.Helper()
	item, err := NewOrderItem(id, description, quantity, price)
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestNewCustomerInfo(t *testing.T) {
	tests := []struct {
		name  string
		buyer CustomerInfo
		valid bool
	}{
		{name: "valid with email", buyer: mustCustomer(t, "Ana", "099", "ana@example.com"), valid: true},
		{name: "valid without email", buyer: mustCustomer(t, "Ana", "099", ""), valid: true},
		{name: "missing name", valid: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewCustomerInfo(test.buyer.Name(), test.buyer.Phone(), test.buyer.Email())
			if test.valid && err != nil {
				t.Fatalf("NewCustomerInfo() error = %v", err)
			}
			if !test.valid && !errors.Is(err, ErrInvalidCustomerInfo) {
				t.Fatalf("NewCustomerInfo() error = %v, want ErrInvalidCustomerInfo", err)
			}
		})
	}
	if _, err := NewCustomerInfo("Ana", "099", "no-es-correo"); !errors.Is(err, ErrInvalidCustomerInfo) {
		t.Fatalf("invalid email error = %v, want ErrInvalidCustomerInfo", err)
	}
}

func mustCustomer(t *testing.T, name, phone, email string) CustomerInfo {
	t.Helper()
	value, err := NewCustomerInfo(name, phone, email)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestDeliveryInfoOnlyAllowsPickup(t *testing.T) {
	if _, err := NewDeliveryInfo(Pickup); err != nil {
		t.Fatalf("NewDeliveryInfo(pickup) error = %v", err)
	}
	if _, err := NewDeliveryInfo("delivery"); !errors.Is(err, ErrInvalidDeliveryInfo) {
		t.Fatalf("NewDeliveryInfo(delivery) error = %v, want ErrInvalidDeliveryInfo", err)
	}
}

func TestNewItemValidatesQuantityAndMoney(t *testing.T) {
	tests := []struct {
		name  string
		qty   int64
		price int64
		want  error
	}{
		{name: "zero quantity", qty: 0, price: 10, want: ErrInvalidQuantity},
		{name: "negative quantity", qty: -1, price: 10, want: ErrInvalidQuantity},
		{name: "negative price", qty: 1, price: -1, want: ErrInvalidMoney},
		{name: "multiplication overflow", qty: math.MaxInt64, price: 2, want: ErrMoneyOverflow},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewOrderItem("p-1", "Cuaderno", test.qty, test.price)
			if !errors.Is(err, test.want) {
				t.Fatalf("NewItem() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestNewGroupsDuplicateProductLinesAndCalculatesIntegerTotal(t *testing.T) {
	createdAt := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	order, err := NewOrder("o-1", validCustomer(t), validDelivery(t), []OrderItem{
		newItem(t, "p-1", "Cuaderno", 2, 125),
		newItem(t, "p-2", "Lápiz", 3, 50),
		newItem(t, "p-1", "Cuaderno", 1, 125),
	}, createdAt)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if order.Status() != Pending || order.TotalCents() != 525 {
		t.Fatalf("status/total = %q/%d, want pending/525", order.Status(), order.TotalCents())
	}
	items := order.Items()
	if len(items) != 2 || items[0].Quantity() != 3 || items[0].LineTotalCents() != 375 {
		t.Fatalf("grouped items = %+v", items)
	}
	items[0] = OrderItem{}
	if order.Items()[0].ProductID() != "p-1" {
		t.Fatal("Items() exposed the order's backing slice")
	}
}

func TestNewRejectsInvalidAndOverflowingOrders(t *testing.T) {
	createdAt := time.Now()
	maxLine := newItem(t, "p-1", "A", math.MaxInt64, 0)
	oneMore := newItem(t, "p-1", "A", 1, 0)
	maxPriceLine := newItem(t, "p-1", "A", 1, math.MaxInt64)
	oneCentLine := newItem(t, "p-2", "B", 1, 1)
	firstSnapshot := newItem(t, "p-3", "A", 1, 10)
	secondSnapshot := newItem(t, "p-3", "A actualizada", 1, 10)
	tests := []struct {
		name  string
		items []OrderItem
		want  error
	}{
		{name: "empty", want: ErrInvalidOrder},
		{name: "zero value item", items: []OrderItem{{}}, want: ErrInvalidOrder},
		{name: "duplicate quantity overflow", items: []OrderItem{maxLine, oneMore}, want: ErrQuantityOverflow},
		{name: "total overflow", items: []OrderItem{maxPriceLine, oneCentLine}, want: ErrMoneyOverflow},
		{name: "conflicting duplicate snapshots", items: []OrderItem{firstSnapshot, secondSnapshot}, want: ErrConflictingDuplicates},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewOrder("o-1", validCustomer(t), validDelivery(t), test.items, createdAt)
			if !errors.Is(err, test.want) {
				t.Fatalf("New() error = %v, want %v", err, test.want)
			}
		})
	}

	if _, err := NewOrder("o-1", CustomerInfo{}, validDelivery(t), []OrderItem{newItem(t, "p-1", "A", 1, 1)}, createdAt); !errors.Is(err, ErrInvalidCustomerInfo) {
		t.Fatalf("invalid customer error = %v, want ErrInvalidCustomerInfo", err)
	}
	if _, err := NewOrder("o-1", validCustomer(t), DeliveryInfo{}, []OrderItem{newItem(t, "p-1", "A", 1, 1)}, createdAt); !errors.Is(err, ErrInvalidDeliveryInfo) {
		t.Fatalf("invalid delivery error = %v, want ErrInvalidDeliveryInfo", err)
	}
}

func TestOrderTransitions(t *testing.T) {
	createdAt := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	completed, err := NewOrder("o-complete", validCustomer(t), validDelivery(t), []OrderItem{newItem(t, "p-1", "A", 1, 100)}, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := completed.Complete(createdAt.Add(time.Hour)); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if err := completed.Complete(createdAt.Add(2 * time.Hour)); !errors.Is(err, ErrOrderNotCompletable) || !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("second Complete() error = %v", err)
	}
	if err := completed.Cancel(createdAt.Add(2 * time.Hour)); !errors.Is(err, ErrOrderNotCancelable) {
		t.Fatalf("Cancel(completed) error = %v", err)
	}
	if _, ok := completed.CompletedAt(); !ok {
		t.Fatal("completed order has no completion time")
	}

	cancelled, err := NewOrder("o-cancel", validCustomer(t), validDelivery(t), []OrderItem{newItem(t, "p-1", "A", 1, 100)}, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := cancelled.Cancel(createdAt.Add(time.Minute)); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if err := cancelled.Complete(createdAt.Add(time.Hour)); !errors.Is(err, ErrOrderNotCompletable) {
		t.Fatalf("Complete(cancelled) error = %v", err)
	}
	if err := cancelled.Cancel(createdAt.Add(2 * time.Hour)); !errors.Is(err, ErrOrderNotCancelable) {
		t.Fatalf("second Cancel() error = %v", err)
	}
}
