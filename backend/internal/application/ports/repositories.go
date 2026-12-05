// Package ports declara las dependencias de persistencia que consumirá aplicación.
package ports

import (
	"context"
	"errors"
	"time"

	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
	"sistemaecommerce/backend/internal/domain/sale"
)

var (
	ErrNotFound = errors.New("registro no encontrado")
	ErrConflict = errors.New("conflicto de persistencia")
)

type ProductQuery struct {
	Search     string
	Offset     int
	Limit      int
	ActiveOnly bool
}

// ProductRepository satisface la consulta de catálogo y administración de productos.
// FindByID/Update devuelven ErrNotFound si falta el producto; Create devuelve
// ErrConflict si el identificador ya existe.
type ProductRepository interface {
	FindByID(ctx context.Context, id product.ID) (product.Product, error)
	List(ctx context.Context, query ProductQuery) ([]product.Product, error)
	Create(ctx context.Context, value product.Product) error
	Update(ctx context.Context, value product.Product) error
}

// InventoryRepository ofrece cambios atómicos de stock y consulta de existencia.
// FindByProductID devuelve ErrNotFound si el producto no tiene fila de inventario.
// Create inicializa el stock al crear el producto asociado y devuelve ErrConflict
// si ya hay una fila. DecreaseIfEnough debe distinguir ErrNotFound de
// inventory.ErrInsufficientStock aunque la actualización condicional afecte cero filas.
// Las escrituras deben rechazar cantidades inválidas (inventory.ErrInvalidQuantity) y
// overflow (inventory.ErrStockOverflow) sin dejar cambios parciales. Un delta negativo
// no disponible devuelve inventory.ErrInsufficientStock; las mutaciones devuelven
// ErrNotFound si falta la fila de inventario.
type InventoryRepository interface {
	FindByProductID(ctx context.Context, id product.ID) (inventory.InventoryItem, error)
	Create(ctx context.Context, value inventory.InventoryItem) error
	DecreaseIfEnough(ctx context.Context, id product.ID, quantity int64) error
	Increase(ctx context.Context, id product.ID, quantity int64) error
	AdjustDelta(ctx context.Context, id product.ID, delta int64) error
}

// OrderRepository crea y consulta pedidos. Create inserta el agregado y sus líneas,
// por lo que debe ejecutarse dentro de Transactor.WithinTransaction. Transition persiste el estado y la fecha
// de la Order ya validada mediante una actualización condicional por ID y expected.
// Transition devuelve ErrNotFound si el pedido no existe y ErrConflict si su estado
// actual no coincide con expected.
type OrderRepository interface {
	// Create devuelve ErrConflict si el identificador ya existe.
	Create(ctx context.Context, value order.Order) error
	FindByID(ctx context.Context, id order.ID) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	// Transition solo acepta expected=pending y un destino completed o cancelled.
	// La discrepancia entre expected y el estado persistido devuelve ErrConflict;
	// un destino de transición inválido devuelve order.ErrInvalidTransition.
	Transition(ctx context.Context, expected order.Status, updated order.Order) error
}

// SaleRepository.Create inserta la venta y sus líneas dentro de la misma transacción.
// SaleRepository debe imponer persistente y atómicamente la unicidad de order_id.
// Create devuelve sale.ErrDuplicateSale si el pedido ya tiene venta y ErrConflict
// si el identificador de venta ya existe; las consultas ausentes devuelven ErrNotFound.
type SaleRepository interface {
	Create(ctx context.Context, value sale.Sale) error
	FindByID(ctx context.Context, id sale.ID) (sale.Sale, error)
	FindByOrderID(ctx context.Context, id order.ID) (sale.Sale, error)
	List(ctx context.Context) ([]sale.Sale, error)
}

type AdminRepository interface {
	// FindByUsername devuelve ErrNotFound si el usuario no existe.
	FindByUsername(ctx context.Context, username string) (admin.Admin, error)
	// CreateInitial devuelve admin.ErrAdminAlreadyExists si ya existe cualquier administrador.
	CreateInitial(ctx context.Context, value admin.Admin) error
}

type SessionRepository interface {
	// Save devuelve ErrConflict si el hash de sesión ya está guardado.
	Save(ctx context.Context, value admin.Session) error
	// FindByHash devuelve ErrNotFound cuando no hay una sesión con ese hash.
	FindByHash(ctx context.Context, idHash string) (admin.Session, error)
	// DeleteByHash devuelve ErrNotFound si no existe la sesión.
	DeleteByHash(ctx context.Context, idHash string) error
	DeleteExpired(ctx context.Context, now time.Time) error
}

// TransactionRepositories reúne los participantes de las operaciones atómicas
// documentadas: producto con inventario inicial, pedido con inventario, pedido
// completado con venta, y administrador con sesión. El Transactor enlaza todos
// los adaptadores usados por el callback a la misma transacción.
type TransactionRepositories struct {
	Products  ProductRepository
	Inventory InventoryRepository
	Orders    OrderRepository
	Sales     SaleRepository
	Admins    AdminRepository
	Sessions  SessionRepository
}

// Transactor ejecuta la función completa en una unidad atómica compartida. Si el
// callback falla revierte; si finaliza bien confirma; devuelve también errores de commit.
// Ante SQLITE_BUSY/SQLITE_LOCKED el callback puede ejecutarse otra vez: los valores
// estables como IDs de agregados deben generarse antes del callback y este no debe
// producir efectos externos.
type Transactor interface {
	WithinTransaction(ctx context.Context, callback func(TransactionRepositories) error) error
}
