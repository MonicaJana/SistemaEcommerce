// Package ports declara las dependencias de persistencia que consumirá aplicación.
package ports

import (
	"context"
	"time"

	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
	"sistemaecommerce/backend/internal/domain/sale"
)

type ProductQuery struct {
	Search     string
	Offset     int
	Limit      int
	ActiveOnly bool
}

type OrderQuery struct {
	Status order.Status
	Offset int
	Limit  int
}

// ProductRepository satisface la consulta de catálogo y administración de productos.
type ProductRepository interface {
	FindByID(ctx context.Context, id product.ID) (product.Product, error)
	List(ctx context.Context, query ProductQuery) ([]product.Product, error)
	Create(ctx context.Context, value product.Product) error
	Update(ctx context.Context, value product.Product) error
}

// InventoryRepository ofrece cambios atómicos de stock y consulta de existencia.
type InventoryRepository interface {
	FindByProductID(ctx context.Context, id product.ID) (inventory.InventoryItem, error)
	DecreaseIfEnough(ctx context.Context, id product.ID, quantity int64) error
	Increase(ctx context.Context, id product.ID, quantity int64) error
	AdjustDelta(ctx context.Context, id product.ID, delta int64) error
}

// OrderRepository crea y consulta pedidos; Transition persiste un cambio ya validado
// verificando que el estado anterior coincida para evitar transiciones repetidas.
type OrderRepository interface {
	Create(ctx context.Context, value order.Order) error
	FindByID(ctx context.Context, id order.ID) (order.Order, error)
	List(ctx context.Context, query OrderQuery) ([]order.Order, error)
	Transition(ctx context.Context, expected order.Status, updated order.Order) error
}

// SaleRepository debe hacer único el vínculo de venta a pedido.
// Create devuelve sale.ErrDuplicateSale si el pedido ya tiene una venta.
type SaleRepository interface {
	Create(ctx context.Context, value sale.Sale) error
	FindByID(ctx context.Context, id sale.ID) (sale.Sale, error)
	FindByOrderID(ctx context.Context, id order.ID) (sale.Sale, error)
}

type AdminRepository interface {
	FindByUsername(ctx context.Context, username string) (admin.Admin, error)
	// CreateInitial devuelve admin.ErrAdminAlreadyExists si ya existe un administrador.
	CreateInitial(ctx context.Context, value admin.Admin) error
}

type SessionRepository interface {
	Save(ctx context.Context, value admin.Session) error
	FindByHash(ctx context.Context, idHash string) (admin.Session, error)
	DeleteByHash(ctx context.Context, idHash string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}

// TransactionRepositories reúne adaptadores enlazados a la misma transacción.
type TransactionRepositories struct {
	Products  ProductRepository
	Inventory InventoryRepository
	Orders    OrderRepository
	Sales     SaleRepository
}

// Transactor ejecuta la función completa en una unidad atómica compartida.
type Transactor interface {
	WithinTransaction(ctx context.Context, callback func(TransactionRepositories) error) error
}
