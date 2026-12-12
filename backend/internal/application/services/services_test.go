package services

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"testing"
	"time"

	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
	"sistemaecommerce/backend/internal/domain/sale"
)

func TestCatalogCreateProductAndInitialInventory(t *testing.T) {
	f := newFixture()
	got, err := f.catalog.CreateProduct(context.Background(), CreateProductInput{Name: "Lápiz", Description: "HB", PriceCents: 35, InitialStock: 12})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == "" || got.Name != "Lápiz" || got.PriceCents != 35 || !got.Active {
		t.Fatalf("product DTO = %+v", got)
	}
	stock, err := f.inventory.GetInventory(context.Background(), got.ID)
	if err != nil || stock.Stock != 12 {
		t.Fatalf("initial inventory = %+v, %v", stock, err)
	}
}

func TestCatalogRollsBackProductWhenInitialInventoryCreationFails(t *testing.T) {
	f := newFixture()
	failure := errors.New("inventory insert failed")
	f.db.failInventoryCreate = failure
	_, err := f.catalog.CreateProduct(context.Background(), CreateProductInput{Name: "Marcador", PriceCents: 80, InitialStock: 5})
	if !errors.Is(err, failure) {
		t.Fatalf("inventory persistence error = %v", err)
	}
	if len(f.db.products) != 0 || len(f.db.stock) != 0 {
		t.Fatal("product transaction was partially committed")
	}
}

func TestCatalogUpdateAndActivation(t *testing.T) {
	f := newFixture()
	seeded := f.seedProduct(t, "p-1", "Cuaderno", 100, 3)
	updated, err := f.catalog.UpdateProduct(context.Background(), UpdateProductInput{ID: string(seeded.ID()), Name: "Cuaderno grande", Description: "A4", PriceCents: 250})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Cuaderno grande" || updated.Description != "A4" || updated.PriceCents != 250 {
		t.Fatalf("updated product = %+v", updated)
	}
	deactivated, err := f.catalog.DeactivateProduct(context.Background(), string(seeded.ID()))
	if err != nil || deactivated.Active {
		t.Fatalf("deactivate = %+v, %v", deactivated, err)
	}
	active, err := f.catalog.ListProducts(context.Background(), ProductFilter{ActiveOnly: true})
	if err != nil || len(active) != 0 {
		t.Fatalf("active products = %v, %v", active, err)
	}
	activated, err := f.catalog.ActivateProduct(context.Background(), string(seeded.ID()))
	if err != nil || !activated.Active {
		t.Fatalf("activate = %+v, %v", activated, err)
	}
}

func TestCatalogUpdatePreservesPersistenceErrorsAndOriginalValue(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Cuaderno", 100, 3)
	failure := errors.New("update rejected")
	f.db.failProductUpdate = failure
	_, err := f.catalog.UpdateProduct(context.Background(), UpdateProductInput{ID: string(p.ID()), Name: "Otro", Description: "", PriceCents: 200})
	if !errors.Is(err, failure) {
		t.Fatalf("update persistence error = %v", err)
	}
	stored := f.db.products[p.ID()]
	if stored.Name() != p.Name() || stored.PriceCents() != p.PriceCents() {
		t.Fatal("failed update changed the stored product")
	}
}

func TestCreateOrderUsesPersistedPricesAndGroupsRepeatedProducts(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Borrador", 125, 10)
	got, err := f.orders.CreateOrder(context.Background(), CreateOrderInput{
		Customer: CustomerInput{Name: "Ana", Phone: "0990000000"}, DeliveryMethod: string(order.Pickup),
		Items: []OrderLineInput{{ProductID: string(p.ID()), Quantity: 2}, {ProductID: string(p.ID()), Quantity: 3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].Quantity != 5 || got.Items[0].UnitPriceCents != 125 || got.Items[0].LineTotalCents != 625 || got.TotalCents != 625 {
		t.Fatalf("order snapshot = %+v", got)
	}
	if f.db.stock[p.ID()] != 5 {
		t.Fatalf("remaining stock = %d, want 5", f.db.stock[p.ID()])
	}
	if len(f.db.orders) != 1 {
		t.Fatalf("stored orders = %d", len(f.db.orders))
	}
	listed, err := f.orders.ListOrders(context.Background())
	if err != nil || len(listed) != 1 || listed[0].ID != got.ID {
		t.Fatalf("order list = %v, %v", listed, err)
	}
	loaded, err := f.orders.GetOrder(context.Background(), got.ID)
	if err != nil || loaded.TotalCents != got.TotalCents {
		t.Fatalf("order lookup = %+v, %v", loaded, err)
	}
}

func TestCreateOrderRejectsInactiveProduct(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Archivador", 200, 7)
	if err := p.Deactivate(); err != nil {
		t.Fatal(err)
	}
	f.db.products[p.ID()] = p
	_, err := f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 1))
	if !errors.Is(err, product.ErrProductUnavailable) {
		t.Fatalf("inactive product error = %v", err)
	}
	var unavailable *OrderProductUnavailableError
	if !errors.As(err, &unavailable) || unavailable.ProductID != string(p.ID()) || unavailable.ProductName != "Archivador" {
		t.Fatalf("inactive product details = %+v, error %v", unavailable, err)
	}
	if f.db.stock[p.ID()] != 7 || len(f.db.orders) != 0 {
		t.Fatal("inactive product attempt changed stock or orders")
	}
}

func TestCreateOrderRejectsProductChangedBeforeTransaction(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Borrador", 100, 5)
	f.orders.transactor = mutatingTransactor{db: f.db, mutate: func() {
		changed := f.db.products[p.ID()]
		_ = changed.ChangePrice(200)
		f.db.products[p.ID()] = changed
	}}
	_, err := f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 2))
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("stale price error = %v", err)
	}
	var changed *OrderPriceChangedError
	if !errors.As(err, &changed) || changed.ProductID != string(p.ID()) || changed.PreviousPrice != 100 || changed.CurrentPrice != 200 {
		t.Fatalf("stale price details = %+v, error %v", changed, err)
	}
	if f.db.stock[p.ID()] != 5 || len(f.db.orders) != 0 {
		t.Fatal("stale-price order changed inventory or orders")
	}
}

func TestCreateOrderInsufficientStockRollsBackEarlierDecreases(t *testing.T) {
	f := newFixture()
	first := f.seedProduct(t, "p-1", "Papel", 100, 5)
	second := f.seedProduct(t, "p-2", "Tinta", 300, 1)
	input := validOrderInput(first.ID(), 2)
	input.Items = append(input.Items, OrderLineInput{ProductID: string(second.ID()), Quantity: 3})
	_, err := f.orders.CreateOrder(context.Background(), input)
	if !errors.Is(err, inventory.ErrInsufficientStock) {
		t.Fatalf("insufficient stock error = %v", err)
	}
	var insufficient *InsufficientStockError
	if !errors.As(err, &insufficient) || insufficient.ProductID != string(second.ID()) || insufficient.ProductName != "Tinta" || insufficient.Requested != 3 || insufficient.Available != 1 {
		t.Fatalf("insufficient stock details = %+v, error %v", insufficient, err)
	}
	if f.db.stock[first.ID()] != 5 || f.db.stock[second.ID()] != 1 || len(f.db.orders) != 0 {
		t.Fatal("failed order did not roll back every stock change")
	}
}

func TestCreateOrderIdentifiesMissingProduct(t *testing.T) {
	f := newFixture()
	_, err := f.orders.CreateOrder(context.Background(), validOrderInput("missing-product", 1))
	if !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("missing product error = %v", err)
	}
	var missing *OrderProductNotFoundError
	if !errors.As(err, &missing) || missing.ProductID != "missing-product" {
		t.Fatalf("missing product details = %+v, error %v", missing, err)
	}
	if len(f.db.orders) != 0 {
		t.Fatal("missing product created an order")
	}
}

func TestCreateOrderRollsBackWhenOrderRepositoryFails(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Regla", 50, 4)
	failure := errors.New("storage unavailable")
	f.db.failOrderCreate = failure
	_, err := f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 2))
	if !errors.Is(err, failure) {
		t.Fatalf("persistence error = %v", err)
	}
	if f.db.stock[p.ID()] != 4 || len(f.db.orders) != 0 {
		t.Fatal("order repository failure did not roll back stock")
	}
}

func TestCancelOrderRestoresStockOnce(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Marcador", 75, 9)
	created, err := f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 4))
	if err != nil {
		t.Fatal(err)
	}
	if f.db.stock[p.ID()] != 5 {
		t.Fatalf("stock after create = %d", f.db.stock[p.ID()])
	}
	cancelled, err := f.orders.CancelOrder(context.Background(), created.ID)
	if err != nil || cancelled.Status != string(order.Cancelled) {
		t.Fatalf("cancel result = %+v, %v", cancelled, err)
	}
	if f.db.stock[p.ID()] != 9 {
		t.Fatalf("stock after cancel = %d, want 9", f.db.stock[p.ID()])
	}
	_, err = f.orders.CancelOrder(context.Background(), created.ID)
	if !errors.Is(err, order.ErrInvalidTransition) {
		t.Fatalf("repeated cancellation error = %v", err)
	}
	if f.db.stock[p.ID()] != 9 {
		t.Fatalf("repeated cancellation restored stock again: %d", f.db.stock[p.ID()])
	}
}

func TestCancelOrderRollsBackStatusWhenStockRestoreFails(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Tijera", 180, 6)
	created, err := f.orders.CreateOrder(context.Background(), validOrderInput(p.ID(), 2))
	if err != nil {
		t.Fatal(err)
	}
	f.db.failInventoryIncrease = errors.New("stock update failed")
	_, err = f.orders.CancelOrder(context.Background(), created.ID)
	if !errors.Is(err, f.db.failInventoryIncrease) {
		t.Fatalf("stock restoration error = %v", err)
	}
	stored := f.db.orders[order.ID(created.ID)]
	if stored.Status() != order.Pending || f.db.stock[p.ID()] != 4 {
		t.Fatalf("partial cancellation: status=%s stock=%d", stored.Status(), f.db.stock[p.ID()])
	}
}

func TestInventoryServiceAdjustsAndDistinguishesMissingRecords(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Sacapuntas", 60, 8)
	got, err := f.inventory.AdjustInventory(context.Background(), string(p.ID()), -3)
	if err != nil || got.Stock != 5 {
		t.Fatalf("adjusted inventory = %+v, %v", got, err)
	}
	_, err = f.inventory.AdjustInventory(context.Background(), string(p.ID()), -6)
	if !errors.Is(err, inventory.ErrInsufficientStock) {
		t.Fatalf("insufficient adjustment error = %v", err)
	}
	if f.db.stock[p.ID()] != 5 {
		t.Fatalf("failed adjustment changed stock to %d", f.db.stock[p.ID()])
	}
	if _, err := f.inventory.GetInventory(context.Background(), "missing"); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("missing product error = %v", err)
	}
	other := f.seedProduct(t, "p-2", "Regla", 40, 0)
	delete(f.db.stock, other.ID())
	if _, err := f.inventory.GetInventory(context.Background(), string(other.ID())); !errors.Is(err, ErrInventoryNotFound) {
		t.Fatalf("missing inventory error = %v", err)
	}
}

func TestOrderInputValidationAndPersistenceErrors(t *testing.T) {
	f := newFixture()
	p := f.seedProduct(t, "p-1", "Goma", 40, 2)
	if _, err := f.orders.CreateOrder(context.Background(), CreateOrderInput{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty order error = %v", err)
	}
	input := validOrderInput(p.ID(), math.MaxInt64)
	input.Items = append(input.Items, OrderLineInput{ProductID: string(p.ID()), Quantity: 1})
	if _, err := f.orders.CreateOrder(context.Background(), input); !errors.Is(err, order.ErrQuantityOverflow) {
		t.Fatalf("group quantity overflow error = %v", err)
	}
	if _, err := f.catalog.GetProduct(context.Background(), "missing"); !errors.Is(err, ErrProductNotFound) {
		t.Fatalf("missing product error = %v", err)
	}
	if _, err := f.orders.GetOrder(context.Background(), "missing"); !errors.Is(err, ErrOrderNotFound) {
		t.Fatalf("missing order error = %v", err)
	}
	f.db.failProductCreate = failureForProductCreate
	if _, err := f.catalog.CreateProduct(context.Background(), CreateProductInput{Name: "Falla", PriceCents: 1, InitialStock: 0}); !errors.Is(err, failureForProductCreate) {
		t.Fatalf("product persistence error = %v", err)
	}
}

var failureForProductCreate = errors.New("product insert failed")

type fixture struct {
	db        *memoryDB
	catalog   *CatalogService
	inventory *InventoryService
	orders    *OrderService
}

func newFixture() fixture {
	db := newMemoryDB()
	repos := memoryRepositories(db)
	tx := &memoryTransactor{db: db}
	return fixture{db: db, catalog: NewCatalogService(repos.Products, repos.Inventory, tx), inventory: NewInventoryService(repos.Products, repos.Inventory), orders: NewOrderService(repos.Products, repos.Inventory, repos.Orders, tx)}
}

func (f fixture) seedProduct(t *testing.T, id, name string, price, stock int64) product.Product {
	t.Helper()
	p, err := product.NewProduct(product.ID(id), name, "", price)
	if err != nil {
		t.Fatal(err)
	}
	i, err := inventory.NewInventoryItem(p.ID(), stock)
	if err != nil {
		t.Fatal(err)
	}
	f.db.products[p.ID()] = p
	f.db.stock[p.ID()] = i.Stock()
	return p
}

func validOrderInput(id product.ID, quantity int64) CreateOrderInput {
	return CreateOrderInput{Customer: CustomerInput{Name: "Cliente", Phone: "0999999999"}, DeliveryMethod: string(order.Pickup), Items: []OrderLineInput{{ProductID: string(id), Quantity: quantity}}}
}

type memoryDB struct {
	products              map[product.ID]product.Product
	stock                 map[product.ID]int64
	orders                map[order.ID]order.Order
	failProductCreate     error
	failProductUpdate     error
	failInventoryCreate   error
	failInventoryIncrease error
	failOrderCreate       error
	failSaleCreate        error
	admins                map[admin.ID]admin.Admin
	sessions              map[string]admin.Session
	sales                 map[sale.ID]sale.Sale
}

func newMemoryDB() *memoryDB {
	return &memoryDB{products: map[product.ID]product.Product{}, stock: map[product.ID]int64{}, orders: map[order.ID]order.Order{}, admins: map[admin.ID]admin.Admin{}, sessions: map[string]admin.Session{}, sales: map[sale.ID]sale.Sale{}}
}
func (d *memoryDB) clone() *memoryDB {
	c := &memoryDB{products: map[product.ID]product.Product{}, stock: map[product.ID]int64{}, orders: map[order.ID]order.Order{}, admins: map[admin.ID]admin.Admin{}, sessions: map[string]admin.Session{}, sales: map[sale.ID]sale.Sale{}, failProductCreate: d.failProductCreate, failProductUpdate: d.failProductUpdate, failInventoryCreate: d.failInventoryCreate, failInventoryIncrease: d.failInventoryIncrease, failOrderCreate: d.failOrderCreate, failSaleCreate: d.failSaleCreate}
	for k, v := range d.products {
		c.products[k] = v
	}
	for k, v := range d.stock {
		c.stock[k] = v
	}
	for k, v := range d.orders {
		c.orders[k] = v
	}
	for k, v := range d.admins {
		c.admins[k] = v
	}
	for k, v := range d.sessions {
		c.sessions[k] = v
	}
	for k, v := range d.sales {
		c.sales[k] = v
	}
	return c
}
func (d *memoryDB) commit(c *memoryDB) {
	d.products = c.products
	d.stock = c.stock
	d.orders = c.orders
	d.admins = c.admins
	d.sessions = c.sessions
	d.sales = c.sales
}

type memoryProductRepo struct{ db *memoryDB }

func (r memoryProductRepo) FindByID(_ context.Context, id product.ID) (product.Product, error) {
	v, ok := r.db.products[id]
	if !ok {
		return product.Product{}, ports.ErrNotFound
	}
	return v, nil
}
func (r memoryProductRepo) List(_ context.Context, q ports.ProductQuery) ([]product.Product, error) {
	out := []product.Product{}
	for _, v := range r.db.products {
		if q.ActiveOnly && !v.Active() {
			continue
		}
		needle := strings.ToLower(q.Search)
		if needle != "" && !strings.Contains(strings.ToLower(v.Name()+" "+v.Description()), needle) {
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name() < out[j].Name() })
	if q.Offset >= len(out) {
		return []product.Product{}, nil
	}
	out = out[q.Offset:]
	if q.Limit > 0 && q.Limit < len(out) {
		out = out[:q.Limit]
	}
	return out, nil
}
func (r memoryProductRepo) Create(_ context.Context, v product.Product) error {
	if r.db.failProductCreate != nil {
		return r.db.failProductCreate
	}
	if _, ok := r.db.products[v.ID()]; ok {
		return ports.ErrConflict
	}
	r.db.products[v.ID()] = v
	return nil
}
func (r memoryProductRepo) Update(_ context.Context, v product.Product) error {
	if r.db.failProductUpdate != nil {
		return r.db.failProductUpdate
	}
	if _, ok := r.db.products[v.ID()]; !ok {
		return ports.ErrNotFound
	}
	r.db.products[v.ID()] = v
	return nil
}

type memoryInventoryRepo struct{ db *memoryDB }

func (r memoryInventoryRepo) FindByProductID(_ context.Context, id product.ID) (inventory.InventoryItem, error) {
	stock, ok := r.db.stock[id]
	if !ok {
		return inventory.InventoryItem{}, ports.ErrNotFound
	}
	return inventory.NewInventoryItem(id, stock)
}
func (r memoryInventoryRepo) Create(_ context.Context, v inventory.InventoryItem) error {
	if r.db.failInventoryCreate != nil {
		return r.db.failInventoryCreate
	}
	if _, ok := r.db.stock[v.ProductID()]; ok {
		return ports.ErrConflict
	}
	if _, ok := r.db.products[v.ProductID()]; !ok {
		return ports.ErrNotFound
	}
	r.db.stock[v.ProductID()] = v.Stock()
	return nil
}
func (r memoryInventoryRepo) DecreaseIfEnough(ctx context.Context, id product.ID, n int64) error {
	v, err := r.FindByProductID(ctx, id)
	if err != nil {
		return err
	}
	if err := v.Decrease(n); err != nil {
		return err
	}
	r.db.stock[id] = v.Stock()
	return nil
}
func (r memoryInventoryRepo) Increase(ctx context.Context, id product.ID, n int64) error {
	if r.db.failInventoryIncrease != nil {
		return r.db.failInventoryIncrease
	}
	v, err := r.FindByProductID(ctx, id)
	if err != nil {
		return err
	}
	if err := v.Increase(n); err != nil {
		return err
	}
	r.db.stock[id] = v.Stock()
	return nil
}
func (r memoryInventoryRepo) AdjustDelta(ctx context.Context, id product.ID, delta int64) error {
	v, err := r.FindByProductID(ctx, id)
	if err != nil {
		return err
	}
	if err := v.Adjust(delta); err != nil {
		return err
	}
	r.db.stock[id] = v.Stock()
	return nil
}

type memoryOrderRepo struct{ db *memoryDB }

func (r memoryOrderRepo) Create(_ context.Context, v order.Order) error {
	if r.db.failOrderCreate != nil {
		return r.db.failOrderCreate
	}
	if _, ok := r.db.orders[v.ID()]; ok {
		return ports.ErrConflict
	}
	r.db.orders[v.ID()] = v
	return nil
}
func (r memoryOrderRepo) FindByID(_ context.Context, id order.ID) (order.Order, error) {
	v, ok := r.db.orders[id]
	if !ok {
		return order.Order{}, ports.ErrNotFound
	}
	return v, nil
}
func (r memoryOrderRepo) List(_ context.Context) ([]order.Order, error) {
	out := make([]order.Order, 0, len(r.db.orders))
	for _, v := range r.db.orders {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out, nil
}
func (r memoryOrderRepo) Transition(_ context.Context, expected order.Status, updated order.Order) error {
	current, ok := r.db.orders[updated.ID()]
	if !ok {
		return ports.ErrNotFound
	}
	if current.Status() != expected {
		return ports.ErrConflict
	}
	if expected != order.Pending || (updated.Status() != order.Completed && updated.Status() != order.Cancelled) {
		return order.ErrInvalidTransition
	}
	r.db.orders[updated.ID()] = updated
	return nil
}

type memoryTransactor struct{ db *memoryDB }

func (t *memoryTransactor) WithinTransaction(ctx context.Context, callback func(ports.TransactionRepositories) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	copy := t.db.clone()
	if err := callback(memoryRepositories(copy)); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	t.db.commit(copy)
	return nil
}

type mutatingTransactor struct {
	db     *memoryDB
	mutate func()
}

func (t mutatingTransactor) WithinTransaction(ctx context.Context, callback func(ports.TransactionRepositories) error) error {
	t.mutate()
	return (&memoryTransactor{db: t.db}).WithinTransaction(ctx, callback)
}

func memoryRepositories(db *memoryDB) ports.TransactionRepositories {
	return ports.TransactionRepositories{Products: memoryProductRepo{db}, Inventory: memoryInventoryRepo{db}, Orders: memoryOrderRepo{db}, Sales: memorySaleRepo{db}, Admins: memoryAdminRepo{db}, Sessions: memorySessionRepo{db}}
}

type memorySaleRepo struct{ db *memoryDB }

func (r memorySaleRepo) Create(_ context.Context, v sale.Sale) error {
	if r.db.failSaleCreate != nil {
		return r.db.failSaleCreate
	}
	for _, old := range r.db.sales {
		if old.OrderID() == v.OrderID() {
			return sale.ErrDuplicateSale
		}
	}
	r.db.sales[v.ID()] = v
	return nil
}
func (r memorySaleRepo) FindByID(_ context.Context, id sale.ID) (sale.Sale, error) {
	if v, ok := r.db.sales[id]; ok {
		return v, nil
	}
	return sale.Sale{}, ports.ErrNotFound
}
func (r memorySaleRepo) FindByOrderID(_ context.Context, id order.ID) (sale.Sale, error) {
	for _, v := range r.db.sales {
		if v.OrderID() == id {
			return v, nil
		}
	}
	return sale.Sale{}, ports.ErrNotFound
}
func (r memorySaleRepo) List(context.Context) ([]sale.Sale, error) {
	out := make([]sale.Sale, 0, len(r.db.sales))
	for _, v := range r.db.sales {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID() < out[j].ID() })
	return out, nil
}

type memoryAdminRepo struct{ db *memoryDB }

func (r memoryAdminRepo) FindByUsername(_ context.Context, username string) (admin.Admin, error) {
	for _, v := range r.db.admins {
		if v.Username() == username {
			return v, nil
		}
	}
	return admin.Admin{}, ports.ErrNotFound
}
func (r memoryAdminRepo) CreateInitial(_ context.Context, v admin.Admin) error {
	if len(r.db.admins) > 0 {
		return admin.ErrAdminAlreadyExists
	}
	r.db.admins[v.ID()] = v
	return nil
}

type memorySessionRepo struct{ db *memoryDB }

func (r memorySessionRepo) Save(_ context.Context, v admin.Session) error {
	if _, ok := r.db.sessions[v.IDHash()]; ok {
		return ports.ErrConflict
	}
	r.db.sessions[v.IDHash()] = v
	return nil
}
func (r memorySessionRepo) FindByHash(_ context.Context, hash string) (admin.Session, error) {
	if v, ok := r.db.sessions[hash]; ok {
		return v, nil
	}
	return admin.Session{}, ports.ErrNotFound
}
func (r memorySessionRepo) DeleteByHash(_ context.Context, hash string) error {
	if _, ok := r.db.sessions[hash]; !ok {
		return ports.ErrNotFound
	}
	delete(r.db.sessions, hash)
	return nil
}
func (r memorySessionRepo) DeleteExpired(_ context.Context, now time.Time) error {
	for k, v := range r.db.sessions {
		if v.ExpiredAt(now) {
			delete(r.db.sessions, k)
		}
	}
	return nil
}
