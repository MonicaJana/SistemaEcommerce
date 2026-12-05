package inventory

import (
	"errors"
	"math"
	"testing"

	"sistemaecommerce/backend/internal/domain/product"
)

func TestNewInventoryValidatesStock(t *testing.T) {
	if _, err := NewInventoryItem("p-1", 0); err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := NewInventoryItem("p-1", -1); !errors.Is(err, ErrInvalidInventory) {
		t.Fatalf("New(negative stock) error = %v, want ErrInvalidInventory", err)
	}
	if _, err := NewInventoryItem(product.ID(""), 1); !errors.Is(err, ErrInvalidInventory) {
		t.Fatalf("New(empty product ID) error = %v, want ErrInvalidInventory", err)
	}
}

func TestInventoryDecreaseAndAvailability(t *testing.T) {
	item, err := NewInventoryItem("p-1", 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := item.CanDecrease(5); err != nil {
		t.Fatalf("CanDecrease() error = %v", err)
	}
	if err := item.Decrease(3); err != nil {
		t.Fatalf("Decrease() error = %v", err)
	}
	if item.Stock() != 2 {
		t.Fatalf("Stock() = %d, want 2", item.Stock())
	}
	if err := item.Decrease(3); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("Decrease(insufficient) error = %v, want ErrInsufficientStock", err)
	}
	if item.Stock() != 2 {
		t.Fatal("failed decrease changed stock")
	}
}

func TestInventoryRejectsInvalidQuantitiesAndOverflow(t *testing.T) {
	item, _ := NewInventoryItem("p-1", 0)
	for _, quantity := range []int64{0, -1} {
		if err := item.Increase(quantity); !errors.Is(err, ErrInvalidQuantity) {
			t.Fatalf("Increase(%d) error = %v, want ErrInvalidQuantity", quantity, err)
		}
		if err := item.Decrease(quantity); !errors.Is(err, ErrInvalidQuantity) {
			t.Fatalf("Decrease(%d) error = %v, want ErrInvalidQuantity", quantity, err)
		}
	}
	maxStock, _ := NewInventoryItem("p-max", math.MaxInt64)
	if err := maxStock.Increase(1); !errors.Is(err, ErrStockOverflow) {
		t.Fatalf("Increase(overflow) error = %v, want ErrStockOverflow", err)
	}
	if maxStock.Stock() != math.MaxInt64 {
		t.Fatal("overflowing increase changed stock")
	}
}

func TestInventoryAdjustDelta(t *testing.T) {
	item, _ := NewInventoryItem("p-1", 4)
	if err := item.Adjust(-2); err != nil || item.Stock() != 2 {
		t.Fatalf("Adjust(-2) = stock %d, error %v", item.Stock(), err)
	}
	if err := item.Adjust(3); err != nil || item.Stock() != 5 {
		t.Fatalf("Adjust(3) = stock %d, error %v", item.Stock(), err)
	}
	if err := item.Adjust(math.MinInt64); !errors.Is(err, ErrInsufficientStock) || errors.Is(err, ErrInvalidQuantity) {
		t.Fatalf("Adjust(MinInt64) error = %v, want ErrInsufficientStock", err)
	}
	if item.Stock() != 5 {
		t.Fatal("invalid adjustment changed stock")
	}
	if err := item.Adjust(math.MaxInt64); !errors.Is(err, ErrStockOverflow) {
		t.Fatalf("Adjust(MaxInt64) error = %v, want ErrStockOverflow", err)
	}
	if item.Stock() != 5 {
		t.Fatal("overflowing adjustment changed stock")
	}
}

func TestZeroValueInventoryCannotBeMutated(t *testing.T) {
	var item InventoryItem
	if err := item.Increase(1); !errors.Is(err, ErrInvalidInventory) {
		t.Fatalf("Increase() error = %v, want ErrInvalidInventory", err)
	}
	if err := item.Adjust(0); !errors.Is(err, ErrInvalidInventory) {
		t.Fatalf("Adjust() error = %v, want ErrInvalidInventory", err)
	}
}
