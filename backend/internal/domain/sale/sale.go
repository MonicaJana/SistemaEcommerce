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

// SaleItem es la instantánea inmutable de una línea vendida.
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

type Sale struct {
	id         ID
	orderID    order.ID
	items      []SaleItem
	totalCents int64
	soldAt     time.Time
}

// NewFromCompletedOrder copia las instantáneas del pedido ya completado.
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
		if item.Quantity() <= 0 || item.UnitPriceCents() < 0 || item.LineTotalCents() < 0 {
			return Sale{}, ErrInvalidAmount
		}
		if total > math.MaxInt64-item.LineTotalCents() {
			return Sale{}, ErrSaleOverflow
		}
		total += item.LineTotalCents()
		saleItems = append(saleItems, SaleItem{
			productID: item.ProductID(), description: item.Description(), quantity: item.Quantity(),
			unitPriceCents: item.UnitPriceCents(), lineTotalCents: item.LineTotalCents(),
		})
	}
	if total != completedOrder.TotalCents() {
		return Sale{}, fmt.Errorf("%w: total no coincide con el pedido", ErrInvalidSale)
	}
	return Sale{id: id, orderID: completedOrder.ID(), items: saleItems, totalCents: total, soldAt: soldAt}, nil
}

func (s Sale) ID() ID            { return s.id }
func (s Sale) OrderID() order.ID { return s.orderID }
func (s Sale) Items() []SaleItem { return append([]SaleItem(nil), s.items...) }
func (s Sale) TotalCents() int64 { return s.totalCents }
func (s Sale) SoldAt() time.Time { return s.soldAt }
