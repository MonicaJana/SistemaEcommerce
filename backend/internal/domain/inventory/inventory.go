package inventory

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"sistemaecommerce/backend/internal/domain/product"
)

var (
	ErrInvalidInventory  = errors.New("inventario inválido")
	ErrInvalidQuantity   = errors.New("cantidad inválida")
	ErrInsufficientStock = errors.New("stock insuficiente")
	ErrStockOverflow     = errors.New("desbordamiento de stock")
)

// InventoryItem protege la existencia y solo permite cambios validados.
type InventoryItem struct {
	productID product.ID
	stock     int64
}

func NewInventoryItem(productID product.ID, stock int64) (InventoryItem, error) {
	productID = product.ID(strings.TrimSpace(string(productID)))
	if productID == "" || stock < 0 {
		return InventoryItem{}, ErrInvalidInventory
	}
	return InventoryItem{productID: productID, stock: stock}, nil
}

func (i InventoryItem) ProductID() product.ID { return i.productID }
func (i InventoryItem) Stock() int64          { return i.stock }

func (i InventoryItem) CanDecrease(quantity int64) error {
	if i.productID == "" || i.stock < 0 {
		return ErrInvalidInventory
	}
	if quantity <= 0 {
		return ErrInvalidQuantity
	}
	if quantity > i.stock {
		return ErrInsufficientStock
	}
	return nil
}

func (i *InventoryItem) Decrease(quantity int64) error {
	if err := i.CanDecrease(quantity); err != nil {
		return err
	}
	i.stock -= quantity
	return nil
}

func (i *InventoryItem) Increase(quantity int64) error {
	if i.productID == "" || i.stock < 0 {
		return ErrInvalidInventory
	}
	if quantity <= 0 {
		return ErrInvalidQuantity
	}
	if i.stock > math.MaxInt64-quantity {
		return ErrStockOverflow
	}
	i.stock += quantity
	return nil
}

// Adjust aplica un delta auditado en la capa de aplicación sin permitir stock negativo.
func (i *InventoryItem) Adjust(delta int64) error {
	if i.productID == "" || i.stock < 0 {
		return ErrInvalidInventory
	}
	if delta == 0 {
		return nil
	}
	if delta > 0 {
		return i.Increase(delta)
	}
	if delta == math.MinInt64 {
		return fmt.Errorf("%w: %w", ErrInsufficientStock, ErrInvalidQuantity)
	}
	return i.Decrease(-delta)
}
