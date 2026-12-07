package sale

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
)

type ID string

var (
	ErrInvalidSale       = errors.New("venta inválida")
	ErrInvalidAmount     = errors.New("importe de venta inválido")
	ErrOrderNotCompleted = errors.New("pedido no completado")
	ErrDuplicateSale     = errors.New("ya existe una venta para el pedido")
	ErrSaleOverflow      = errors.New("desbordamiento al calcular venta")
)

// SaleItem representa un producto incluido en una venta.
// Conserva una copia de su descripción, cantidad y precio
// para mantener la información que tenía al momento de la venta.
type SaleItem struct {
	productID      product.ID
	description    string
	quantity       int64
	unitPriceCents int64
	lineTotalCents int64
}

func (i SaleItem) ProductID() product.ID { return i.productID }
func (i SaleItem) Description() string   { return i.description }
func (i SaleItem) Quantity() int64       { return i.quantity }
func (i SaleItem) UnitPriceCents() int64 { return i.unitPriceCents }
func (i SaleItem) LineTotalCents() int64 { return i.lineTotalCents }

// NewSaleItem crea una línea de venta con los datos almacenados.
// Comprueba que la información del producto, la cantidad y los importes sean válidos.
func NewSaleItem(productID product.ID, description string, quantity, unitPriceCents, lineTotalCents int64) (SaleItem, error) {
	item := SaleItem{productID: productID, description: strings.TrimSpace(description), quantity: quantity, unitPriceCents: unitPriceCents, lineTotalCents: lineTotalCents}
	if err := item.validate(); err != nil {
		return SaleItem{}, err
	}
	return item, nil
}

// Sale representa una venta realizada a partir de un pedido completado.
// Almacena los productos vendidos, el importe total y la fecha de la venta.
type Sale struct {
	id         ID
	orderID    order.ID
	items      []SaleItem
	totalCents int64
	soldAt     time.Time
}

// NewFromCompletedOrder crea una venta a partir de un pedido completado.
// Copia los productos y sus precios, comprueba que los importes coincidan
// con el total del pedido y registra la fecha de la venta.
func NewFromCompletedOrder(id ID, completedOrder order.Order, soldAt time.Time) (Sale, error) {
	id = ID(strings.TrimSpace(string(id)))
	if id == "" || soldAt.IsZero() {
		return Sale{}, ErrInvalidSale
	}
	completedAt, hasCompletionTime := completedOrder.CompletedAt()
	if completedOrder.ID() == "" || completedOrder.Status() != order.Completed || !hasCompletionTime {
		return Sale{}, ErrOrderNotCompleted
	}
	if soldAt.Before(completedAt) {
		return Sale{}, ErrInvalidSale
	}

	items := completedOrder.Items()
	if len(items) == 0 {
		return Sale{}, ErrInvalidSale
	}
	saleItems := make([]SaleItem, 0, len(items))
	var total int64
	for _, item := range items {
		line := SaleItem{
			productID: item.ProductID(), description: item.Description(), quantity: item.Quantity(),
			unitPriceCents: item.UnitPriceCents(), lineTotalCents: item.LineTotalCents(),
		}
		if err := line.validate(); err != nil {
			return Sale{}, err
		}
		if total > math.MaxInt64-line.lineTotalCents {
			return Sale{}, ErrSaleOverflow
		}
		total += line.lineTotalCents
		saleItems = append(saleItems, line)
	}
	if completedOrder.TotalCents() < 0 || total != completedOrder.TotalCents() {
		return Sale{}, fmt.Errorf("%w: total no coincide con el pedido", ErrInvalidSale)
	}
	return Sale{id: id, orderID: completedOrder.ID(), items: saleItems, totalCents: total, soldAt: soldAt}, nil
}

func (s Sale) ID() ID            { return s.id }
func (s Sale) OrderID() order.ID { return s.orderID }
func (s Sale) Items() []SaleItem { return append([]SaleItem(nil), s.items...) }
func (s Sale) TotalCents() int64 { return s.totalCents }
func (s Sale) SoldAt() time.Time { return s.soldAt }

// Reconstitute reconstruye una venta a partir de los datos almacenados.
// Valida sus productos e importes para comprobar que la información sea consistente.
func Reconstitute(id ID, orderID order.ID, items []SaleItem, totalCents int64, soldAt time.Time) (Sale, error) {
	id = ID(strings.TrimSpace(string(id)))
	orderID = order.ID(strings.TrimSpace(string(orderID)))
	if id == "" || orderID == "" || soldAt.IsZero() || len(items) == 0 || totalCents < 0 {
		return Sale{}, ErrInvalidSale
	}
	var sum int64
	copyItems := append([]SaleItem(nil), items...)
	for _, item := range copyItems {
		if err := item.validate(); err != nil {
			return Sale{}, err
		}
		if sum > math.MaxInt64-item.lineTotalCents {
			return Sale{}, ErrSaleOverflow
		}
		sum += item.lineTotalCents
	}
	if sum != totalCents {
		return Sale{}, ErrInvalidSale
	}
	return Sale{id: id, orderID: orderID, items: copyItems, totalCents: totalCents, soldAt: soldAt}, nil
}

// validate comprueba que los datos de un producto vendido sean válidos.
// También verifica que el importe de la línea coincida con el precio
// unitario multiplicado por la cantidad.
func (i SaleItem) validate() error {
	if strings.TrimSpace(string(i.productID)) == "" || strings.TrimSpace(i.description) == "" || i.quantity <= 0 || i.unitPriceCents < 0 || i.lineTotalCents < 0 {
		return ErrInvalidAmount
	}
	if i.unitPriceCents != 0 && i.quantity > math.MaxInt64/i.unitPriceCents {
		return ErrSaleOverflow
	}
	if i.unitPriceCents*i.quantity != i.lineTotalCents {
		return ErrInvalidAmount
	}
	return nil
}
