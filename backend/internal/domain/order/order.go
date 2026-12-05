package order

import (
	"errors"
	"fmt"
	"math"
	"net/mail"
	"strings"
	"time"

	"sistemaecommerce/backend/internal/domain/product"
)

type ID string
type Status string
type DeliveryMethod string

const (
	Pending   Status = "pending"
	Completed Status = "completed"
	Cancelled Status = "cancelled"

	Pickup DeliveryMethod = "pickup"
)

var (
	ErrInvalidOrder          = errors.New("pedido inválido")
	ErrInvalidCustomerInfo   = errors.New("información del cliente inválida")
	ErrInvalidDeliveryInfo   = errors.New("información de retiro inválida")
	ErrInvalidQuantity       = errors.New("cantidad inválida")
	ErrInvalidMoney          = errors.New("importe inválido")
	ErrMoneyOverflow         = errors.New("desbordamiento al calcular importes")
	ErrQuantityOverflow      = errors.New("desbordamiento al sumar cantidades")
	ErrInvalidTransition     = errors.New("transición de estado no permitida")
	ErrOrderNotCancelable    = errors.New("pedido no cancelable")
	ErrOrderNotCompletable   = errors.New("pedido no completable")
	ErrConflictingDuplicates = errors.New("líneas duplicadas tienen instantáneas distintas")
)

// CustomerInfo es un valor asociado a Order, no una entidad persistente propia.
type CustomerInfo struct {
	name  string
	phone string
	email string
}

func NewCustomerInfo(name, phone, email string) (CustomerInfo, error) {
	name = strings.TrimSpace(name)
	phone = strings.TrimSpace(phone)
	email = strings.TrimSpace(email)
	if name == "" || phone == "" {
		return CustomerInfo{}, ErrInvalidCustomerInfo
	}
	if email != "" {
		parsed, err := mail.ParseAddress(email)
		if err != nil || parsed.Address != email {
			return CustomerInfo{}, fmt.Errorf("%w: correo inválido", ErrInvalidCustomerInfo)
		}
	}
	return CustomerInfo{name: name, phone: phone, email: email}, nil
}

func (c CustomerInfo) Name() string  { return c.name }
func (c CustomerInfo) Phone() string { return c.phone }
func (c CustomerInfo) Email() string { return c.email }

func (c CustomerInfo) valid() bool {
	if strings.TrimSpace(c.name) == "" || strings.TrimSpace(c.phone) == "" {
		return false
	}
	if c.email == "" {
		return true
	}
	parsed, err := mail.ParseAddress(c.email)
	return err == nil && parsed.Address == c.email
}

// DeliveryInfo limita la modalidad inicial a retiro local.
type DeliveryInfo struct {
	method DeliveryMethod
}

func NewDeliveryInfo(method DeliveryMethod) (DeliveryInfo, error) {
	if method != Pickup {
		return DeliveryInfo{}, ErrInvalidDeliveryInfo
	}
	return DeliveryInfo{method: method}, nil
}

func (d DeliveryInfo) Method() DeliveryMethod { return d.method }
func (d DeliveryInfo) valid() bool            { return d.method == Pickup }

// OrderItem conserva precio y descripción de producto tal como estaban al crear el pedido.
type OrderItem struct {
	productID      product.ID
	description    string
	quantity       int64
	unitPriceCents int64
	lineTotalCents int64
}

func NewOrderItem(productID product.ID, description string, quantity, unitPriceCents int64) (OrderItem, error) {
	productID = product.ID(strings.TrimSpace(string(productID)))
	description = strings.TrimSpace(description)
	if strings.TrimSpace(string(productID)) == "" || description == "" {
		return OrderItem{}, ErrInvalidOrder
	}
	if quantity <= 0 {
		return OrderItem{}, ErrInvalidQuantity
	}
	if unitPriceCents < 0 {
		return OrderItem{}, ErrInvalidMoney
	}
	lineTotal, err := multiplyMoney(unitPriceCents, quantity)
	if err != nil {
		return OrderItem{}, err
	}
	return OrderItem{
		productID: productID, description: description, quantity: quantity,
		unitPriceCents: unitPriceCents, lineTotalCents: lineTotal,
	}, nil
}

func (i OrderItem) ProductID() product.ID { return i.productID }
func (i OrderItem) Description() string   { return i.description }
func (i OrderItem) Quantity() int64       { return i.quantity }
func (i OrderItem) UnitPriceCents() int64 { return i.unitPriceCents }
func (i OrderItem) LineTotalCents() int64 { return i.lineTotalCents }

type Order struct {
	id          ID
	customer    CustomerInfo
	delivery    DeliveryInfo
	status      Status
	items       []OrderItem
	totalCents  int64
	createdAt   time.Time
	completedAt time.Time
	cancelledAt time.Time
}

func NewOrder(id ID, customer CustomerInfo, delivery DeliveryInfo, items []OrderItem, createdAt time.Time) (Order, error) {
	id = ID(strings.TrimSpace(string(id)))
	if id == "" || len(items) == 0 || createdAt.IsZero() {
		return Order{}, ErrInvalidOrder
	}
	if !customer.valid() {
		return Order{}, ErrInvalidCustomerInfo
	}
	if !delivery.valid() {
		return Order{}, ErrInvalidDeliveryInfo
	}

	groupedItems, err := groupDuplicateItems(items)
	if err != nil {
		return Order{}, err
	}
	total, err := sumLineTotals(groupedItems)
	if err != nil {
		return Order{}, err
	}

	return Order{
		id: id, customer: customer, delivery: delivery, status: Pending,
		items: groupedItems, totalCents: total, createdAt: createdAt,
	}, nil
}

func (o Order) ID() ID                         { return o.id }
func (o Order) Customer() CustomerInfo         { return o.customer }
func (o Order) Delivery() DeliveryInfo         { return o.delivery }
func (o Order) Status() Status                 { return o.status }
func (o Order) TotalCents() int64              { return o.totalCents }
func (o Order) CreatedAt() time.Time           { return o.createdAt }
func (o Order) Items() []OrderItem             { return append([]OrderItem(nil), o.items...) }
func (o Order) CompletedAt() (time.Time, bool) { return o.completedAt, !o.completedAt.IsZero() }
func (o Order) CancelledAt() (time.Time, bool) { return o.cancelledAt, !o.cancelledAt.IsZero() }

func (o *Order) Complete(at time.Time) error {
	if o.status != Pending {
		return fmt.Errorf("%w: %w", ErrOrderNotCompletable, ErrInvalidTransition)
	}
	if at.IsZero() || at.Before(o.createdAt) {
		return ErrInvalidOrder
	}
	o.status = Completed
	o.completedAt = at
	return nil
}

func (o *Order) Cancel(at time.Time) error {
	if o.status != Pending {
		return fmt.Errorf("%w: %w", ErrOrderNotCancelable, ErrInvalidTransition)
	}
	if at.IsZero() || at.Before(o.createdAt) {
		return ErrInvalidOrder
	}
	o.status = Cancelled
	o.cancelledAt = at
	return nil
}

func groupDuplicateItems(items []OrderItem) ([]OrderItem, error) {
	grouped := make([]OrderItem, 0, len(items))
	indexByProduct := make(map[product.ID]int, len(items))
	for _, item := range items {
		if err := item.validate(); err != nil {
			return nil, err
		}
		index, exists := indexByProduct[item.productID]
		if !exists {
			indexByProduct[item.productID] = len(grouped)
			grouped = append(grouped, item)
			continue
		}

		current := grouped[index]
		if current.description != item.description || current.unitPriceCents != item.unitPriceCents {
			return nil, ErrConflictingDuplicates
		}
		if current.quantity > math.MaxInt64-item.quantity {
			return nil, ErrQuantityOverflow
		}
		merged, err := NewOrderItem(current.productID, current.description, current.quantity+item.quantity, current.unitPriceCents)
		if err != nil {
			return nil, err
		}
		grouped[index] = merged
	}
	return grouped, nil
}

func (i OrderItem) validate() error {
	if i.productID == "" || strings.TrimSpace(i.description) == "" {
		return ErrInvalidOrder
	}
	if i.quantity <= 0 {
		return ErrInvalidQuantity
	}
	if i.unitPriceCents < 0 || i.lineTotalCents < 0 {
		return ErrInvalidMoney
	}
	expected, err := multiplyMoney(i.unitPriceCents, i.quantity)
	if err != nil {
		return err
	}
	if expected != i.lineTotalCents {
		return ErrInvalidOrder
	}
	return nil
}

func sumLineTotals(items []OrderItem) (int64, error) {
	var total int64
	for _, item := range items {
		if total > math.MaxInt64-item.lineTotalCents {
			return 0, ErrMoneyOverflow
		}
		total += item.lineTotalCents
	}
	return total, nil
}

func multiplyMoney(unitPriceCents, quantity int64) (int64, error) {
	if quantity <= 0 {
		return 0, ErrInvalidQuantity
	}
	if unitPriceCents < 0 {
		return 0, ErrInvalidMoney
	}
	if unitPriceCents != 0 && quantity > math.MaxInt64/unitPriceCents {
		return 0, ErrMoneyOverflow
	}
	return unitPriceCents * quantity, nil
}
