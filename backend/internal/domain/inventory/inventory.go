package inventory

import (
	"errors"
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

// InventoryItem representa el inventario de un producto.
// Guarda su identificador y la cantidad disponible en stock
type InventoryItem struct {
	productID product.ID
	stock     int64
}

// NewInventoryItem crea un registro de inventario para un producto.
// Comprueba que el identificador sea válido y que el stock no sea negativo.
func NewInventoryItem(productID product.ID, stock int64) (InventoryItem, error) {
	productID = product.ID(strings.TrimSpace(string(productID)))
	if productID == "" || stock < 0 {
		return InventoryItem{}, ErrInvalidInventory
	}
	return InventoryItem{productID: productID, stock: stock}, nil
}

func (i InventoryItem) ProductID() product.ID { return i.productID }
func (i InventoryItem) Stock() int64          { return i.stock }

// CanDecrease comprueba si es posible descontar una cantidad del inventario.
// Valida que la cantidad sea positiva y que exista suficiente stock.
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

// Decrease descuenta una cantidad del stock disponible.
// Primero comprueba que la operación sea válida antes de modificar el inventario.
func (i *InventoryItem) Decrease(quantity int64) error {
	if err := i.CanDecrease(quantity); err != nil {
		return err
	}
	i.stock -= quantity
	return nil
}

// Increase aumenta la cantidad disponible en el inventario.
// Comprueba que la cantidad sea válida y que el resultado no supere el límite permitido.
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

// Adjust modifica el stock según la cantidad indicada.
// Los valores positivos aumentan el inventario y los negativos lo reducen.
// No permite que el stock quede en un valor negativo.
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
		return ErrInsufficientStock
	}
	return i.Decrease(-delta)
}
