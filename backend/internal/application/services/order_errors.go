package services

import (
	"fmt"

	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/product"
)

// InsufficientStockError carries the stock snapshot read in the failed order transaction.
type InsufficientStockError struct {
	ProductID   string
	ProductName string
	Requested   int64
	Available   int64
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("insufficient stock for product %q: requested %d, available %d", e.ProductID, e.Requested, e.Available)
}

func (e *InsufficientStockError) Unwrap() error { return inventory.ErrInsufficientStock }

// OrderProductNotFoundError identifies the requested product without exposing repository details.
type OrderProductNotFoundError struct{ ProductID string }

func (e *OrderProductNotFoundError) Error() string {
	return fmt.Sprintf("order product %q: %v", e.ProductID, ErrProductNotFound)
}

func (e *OrderProductNotFoundError) Unwrap() error { return ErrProductNotFound }

// OrderProductUnavailableError identifies a product that exists but is inactive.
type OrderProductUnavailableError struct {
	ProductID   string
	ProductName string
}

func (e *OrderProductUnavailableError) Error() string {
	return fmt.Sprintf("order product %q is unavailable", e.ProductID)
}

func (e *OrderProductUnavailableError) Unwrap() error { return product.ErrProductUnavailable }

// OrderPriceChangedError distinguishes a price update from stock and state conflicts.
type OrderPriceChangedError struct {
	ProductID     string
	ProductName   string
	PreviousPrice int64
	CurrentPrice  int64
}

func (e *OrderPriceChangedError) Error() string {
	return fmt.Sprintf("price changed for order product %q", e.ProductID)
}

func (e *OrderPriceChangedError) Unwrap() error { return ErrConflict }
