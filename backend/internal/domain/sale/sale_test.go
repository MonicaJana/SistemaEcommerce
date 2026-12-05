package sale

import (
	"errors"
	"math"
	"testing"
	"time"

	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
)

func completedOrder(t *testing.T) order.Order {
	t.Helper()
	customer, err := order.NewCustomerInfo("Ana", "099", "")
	if err != nil {
		t.Fatal(err)
	}
	delivery, err := order.NewDeliveryInfo(order.Pickup)
	if err != nil {
		t.Fatal(err)
	}
	item, err := order.NewOrderItem(product.ID("p-1"), "Cuaderno histórico", 2, 125)
	if err != nil {
		t.Fatal(err)
	}
	createdAt := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	value, err := order.NewOrder("o-1", customer, delivery, []order.OrderItem{item}, createdAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := value.Complete(createdAt.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestNewFromCompletedOrderCopiesHistoricalData(t *testing.T) {
	completed := completedOrder(t)
	soldAt := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	value, err := NewFromCompletedOrder("s-1", completed, soldAt)
	if err != nil {
		t.Fatalf("NewFromCompletedOrder() error = %v", err)
	}
	if value.OrderID() != completed.ID() || value.TotalCents() != 250 {
		t.Fatalf("sale order/total = %q/%d", value.OrderID(), value.TotalCents())
	}
	items := value.Items()
	if len(items) != 1 || items[0].Description() != "Cuaderno histórico" || items[0].UnitPriceCents() != 125 {
		t.Fatalf("sale items did not preserve snapshots: %+v", items)
	}
	items[0] = SaleItem{}
	if value.Items()[0].ProductID() != "p-1" {
		t.Fatal("Items() exposed the sale's backing slice")
	}
}

func TestSaleRequiresCompletedOrder(t *testing.T) {
	pending, err := order.NewOrder("o-pending", mustCustomer(t), mustDelivery(t), mustItem(t), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewFromCompletedOrder("s-2", pending, time.Now()); !errors.Is(err, ErrOrderNotCompleted) {
		t.Fatalf("NewFromCompletedOrder(pending) error = %v, want ErrOrderNotCompleted", err)
	}
}

func TestSaleRejectsTimeBeforeCompletion(t *testing.T) {
	completed := completedOrder(t)
	if _, err := NewFromCompletedOrder("s-1", completed, completed.CreatedAt()); !errors.Is(err, ErrInvalidSale) {
		t.Fatalf("NewFromCompletedOrder(early) error = %v, want ErrInvalidSale", err)
	}
}

func TestSaleItemValidatesLineAmount(t *testing.T) {
	tests := []struct {
		name string
		item SaleItem
		want error
	}{
		{name: "valid cents", item: SaleItem{productID: "p-1", description: "A", quantity: 2, unitPriceCents: 125, lineTotalCents: 250}},
		{name: "missing product", item: SaleItem{description: "A", quantity: 1, unitPriceCents: 1, lineTotalCents: 1}, want: ErrInvalidAmount},
		{name: "negative quantity", item: SaleItem{productID: "p-1", description: "A", quantity: -1, unitPriceCents: 1, lineTotalCents: 0}, want: ErrInvalidAmount},
		{name: "negative price", item: SaleItem{productID: "p-1", description: "A", quantity: 1, unitPriceCents: -1, lineTotalCents: 0}, want: ErrInvalidAmount},
		{name: "line total mismatch", item: SaleItem{productID: "p-1", description: "A", quantity: 2, unitPriceCents: 125, lineTotalCents: 249}, want: ErrInvalidAmount},
		{name: "line multiplication overflow", item: SaleItem{productID: "p-1", description: "A", quantity: 2, unitPriceCents: math.MaxInt64, lineTotalCents: 0}, want: ErrSaleOverflow},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.item.validate()
			if !errors.Is(err, test.want) {
				t.Fatalf("validate() error = %v, want %v", err, test.want)
			}
		})
	}
}

func mustCustomer(t *testing.T) order.CustomerInfo {
	t.Helper()
	value, err := order.NewCustomerInfo("Ana", "099", "")
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func mustDelivery(t *testing.T) order.DeliveryInfo {
	t.Helper()
	value, err := order.NewDeliveryInfo(order.Pickup)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func mustItem(t *testing.T) []order.OrderItem {
	t.Helper()
	value, err := order.NewOrderItem("p-1", "Cuaderno", 1, 100)
	if err != nil {
		t.Fatal(err)
	}
	return []order.OrderItem{value}
}
