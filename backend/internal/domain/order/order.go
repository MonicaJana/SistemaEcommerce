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

// CustomerInfo almacena los datos de contacto del cliente asociados a un pedido.
// Incluye su nombre, teléfono y correo electrónico.
type CustomerInfo struct {
	name  string
	phone string
	email string
}

// NewCustomerInfo crea los datos de contacto del cliente.
// Comprueba que el nombre y el teléfono estén presentes y que el correo,
// si se proporciona, tenga un formato válido.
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

// valid comprueba que los datos de contacto del cliente sean correctos.
// El correo electrónico es opcional, pero debe tener un formato válido si se proporciona.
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

// DeliveryInfo almacena la modalidad de entrega del pedido.
// Actualmente, el sistema permite únicamente el retiro en el local.
type DeliveryInfo struct {
	method DeliveryMethod
}

// NewDeliveryInfo crea la información de entrega del pedido.
// Comprueba que la modalidad seleccionada sea una opción permitida.
func NewDeliveryInfo(method DeliveryMethod) (DeliveryInfo, error) {
	if method != Pickup {
		return DeliveryInfo{}, ErrInvalidDeliveryInfo
	}
	return DeliveryInfo{method: method}, nil
}

func (d DeliveryInfo) Method() DeliveryMethod { return d.method }
func (d DeliveryInfo) valid() bool            { return d.method == Pickup }

// OrderItem representa un producto incluido en un pedido.
// Conserva su descripción y precio original para mantener los datos
// que tenía el producto al momento de realizar la compra.
type OrderItem struct {
	productID      product.ID
	description    string
	quantity       int64
	unitPriceCents int64
	lineTotalCents int64
}

// NewOrderItem crea una línea de pedido con los datos del producto.
// Valida el identificador, la descripción, la cantidad y el precio.
// También calcula el importe total de la línea.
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

// Order representa un pedido realizado por un cliente.
// Almacena sus datos, los productos solicitados, el importe total,
// su estado actual y las fechas de creación, finalización o cancelación.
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

// NewOrder crea un pedido con los datos del cliente y los productos seleccionados.
// Valida la información recibida, agrupa los productos repetidos,
// calcula el importe total y establece el estado inicial como pendiente.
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

// Complete marca el pedido como completado.
// Solo permite completar pedidos pendientes y registra la fecha
// en que se realizó el cambio de estado.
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

// Cancel marca el pedido como cancelado.
// Solo permite cancelar pedidos pendientes y registra la fecha
// en que se realizó la cancelación.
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

// groupDuplicateItems agrupa las líneas que pertenecen al mismo producto.
// Suma sus cantidades cuando tienen la misma descripción y precio.
// Si los datos del mismo producto son diferentes, devuelve un error.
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

// validate comprueba que los datos de una línea de pedido sean válidos.
// También verifica que el importe total coincida con el precio unitario
// multiplicado por la cantidad.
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

// sumLineTotals suma los importes de todas las líneas del pedido.
// Comprueba que el resultado no supere el valor máximo permitido.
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

// multiplyMoney calcula el importe de una línea multiplicando
// el precio unitario por la cantidad de productos.
// Valida los valores y comprueba que el resultado no exceda el límite permitido.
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
