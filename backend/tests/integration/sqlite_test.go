package integration

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/application/services"
	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
	"sistemaecommerce/backend/internal/domain/sale"
	sqliteinfra "sistemaecommerce/backend/internal/infrastructure/sqlite"
	sqliterepositories "sistemaecommerce/backend/internal/infrastructure/sqlite/repositories"
)

func database(t *testing.T) (*sql.DB, ports.Transactor, ports.TransactionRepositories) {
	t.Helper()
	db, err := sqliteinfra.Open(context.Background(), filepath.Join(t.TempDir(), "ecommerce.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close DB: %v", err)
		}
	})
	return db, sqliterepositories.NewTransactor(db), sqliterepositories.NewRepositories(db)
}

func TestSQLiteMigrationsAndProductInventoryCRUD(t *testing.T) {
	db, tx, repo := database(t)
	ctx := context.Background()
	p := testProduct(t, "00000000-0000-4000-8000-000000000001")
	if err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error {
		if err := r.Products.Create(ctx, p); err != nil {
			return err
		}
		return r.Inventory.Create(ctx, mustInventory(t, p.ID(), 8))
	}); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Products.FindByID(ctx, p.ID())
	if err != nil || got.Name() != p.Name() {
		t.Fatalf("product round trip = %+v, %v", got, err)
	}
	stock, err := repo.Inventory.FindByProductID(ctx, p.ID())
	if err != nil || stock.Stock() != 8 {
		t.Fatalf("inventory round trip = %+v, %v", stock, err)
	}
	if err := repo.Inventory.DecreaseIfEnough(ctx, p.ID(), 3); err != nil {
		t.Fatal(err)
	}
	if err := repo.Inventory.DecreaseIfEnough(ctx, p.ID(), 99); !errors.Is(err, inventory.ErrInsufficientStock) {
		t.Fatalf("insufficient stock error = %v", err)
	}
	if err := repo.Inventory.AdjustDelta(ctx, p.ID(), 2); err != nil {
		t.Fatal(err)
	}
	stock, err = repo.Inventory.FindByProductID(ctx, p.ID())
	if err != nil || stock.Stock() != 7 {
		t.Fatalf("updated stock = %d, %v", stock.Stock(), err)
	}
	if err := p.ChangeDetails("Cuaderno universitario", "A4"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Products.Update(ctx, p); err != nil {
		t.Fatal(err)
	}
	listed, err := repo.Products.List(ctx, ports.ProductQuery{Search: "universitario", ActiveOnly: true})
	if err != nil || len(listed) != 1 || listed[0].ID() != p.ID() {
		t.Fatalf("product list = %v, %v", listed, err)
	}
	if err := repo.Inventory.DecreaseIfEnough(ctx, "00000000-0000-4000-8000-000000000099", 1); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing inventory error = %v", err)
	}
	if err := repo.Inventory.AdjustDelta(ctx, "00000000-0000-4000-8000-000000000099", -1<<63); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("minimum delta for missing inventory error = %v", err)
	}
	var tables int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('products','inventory','orders','order_items','sales','sale_items','admins','sessions')`).Scan(&tables); err != nil || tables != 8 {
		t.Fatalf("migrated tables = %d, %v", tables, err)
	}
	var indexes int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type='index' AND name IN ('products_name_id','orders_created_at','order_items_product_id','sales_sold_at','sale_items_product_id','sessions_expires_at','sessions_admin_id','admins_single_initial')`).Scan(&indexes); err != nil || indexes != 8 {
		t.Fatalf("expected query and foreign-key indexes, found %d: %v", indexes, err)
	}
	var busyTimeout, foreignKeys int
	if err := db.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil || busyTimeout != 5000 {
		t.Fatalf("busy_timeout = %d, %v", busyTimeout, err)
	}
	if err := db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, %v", foreignKeys, err)
	}
	if db.Stats().MaxOpenConnections != 1 {
		t.Fatalf("max open connections = %d", db.Stats().MaxOpenConnections)
	}
	if err := repo.Products.Create(ctx, testProduct(t, "not-a-uuid")); err == nil {
		t.Fatal("database accepted a non-UUID ID")
	}
	maxProduct := testProduct(t, "00000000-0000-4000-8000-000000000002")
	if err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error {
		if err := r.Products.Create(ctx, maxProduct); err != nil {
			return err
		}
		return r.Inventory.Create(ctx, mustInventory(t, maxProduct.ID(), 1<<63-1))
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Inventory.Increase(ctx, maxProduct.ID(), 1); !errors.Is(err, inventory.ErrStockOverflow) {
		t.Fatalf("stock overflow error = %v", err)
	}
}

func TestSQLiteOrderInsufficientStockReportsSnapshotAndRollsBackAllChanges(t *testing.T) {
	_, tx, repo := database(t)
	ctx := context.Background()
	first := testProduct(t, "00000000-0000-4000-8000-000000000051")
	second, err := product.NewProduct(product.ID("00000000-0000-4000-8000-000000000052"), "Esfero", "Tinta azul", 75)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error {
		if err := r.Products.Create(ctx, first); err != nil {
			return err
		}
		if err := r.Inventory.Create(ctx, mustInventory(t, first.ID(), 4)); err != nil {
			return err
		}
		if err := r.Products.Create(ctx, second); err != nil {
			return err
		}
		return r.Inventory.Create(ctx, mustInventory(t, second.ID(), 1))
	}); err != nil {
		t.Fatal(err)
	}

	orders := services.NewOrderService(repo.Products, repo.Inventory, repo.Orders, tx)
	_, err = orders.CreateOrder(ctx, services.CreateOrderInput{
		Customer:       services.CustomerInput{Name: "Ana", Phone: "0991234567"},
		DeliveryMethod: string(order.Pickup),
		Items: []services.OrderLineInput{
			{ProductID: string(first.ID()), Quantity: 2},
			{ProductID: string(second.ID()), Quantity: 2},
		},
	})
	var insufficient *services.InsufficientStockError
	if !errors.As(err, &insufficient) {
		t.Fatalf("order error = %v, want detailed insufficient stock", err)
	}
	if insufficient.ProductID != string(second.ID()) || insufficient.ProductName != "Esfero" || insufficient.Requested != 2 || insufficient.Available != 1 {
		t.Fatalf("insufficient stock details = %+v", insufficient)
	}
	for id, want := range map[product.ID]int64{first.ID(): 4, second.ID(): 1} {
		stock, err := repo.Inventory.FindByProductID(ctx, id)
		if err != nil || stock.Stock() != want {
			t.Fatalf("stock for %s = %d, %v; want %d", id, stock.Stock(), err, want)
		}
	}
	stored, err := repo.Orders.List(ctx)
	if err != nil || len(stored) != 0 {
		t.Fatalf("orders after rejected transaction = %v, %v", stored, err)
	}
}

func TestSQLiteOrderTransitionAndSaleUniqueness(t *testing.T) {
	_, tx, repo := database(t)
	ctx := context.Background()
	p := testProduct(t, "00000000-0000-4000-8000-000000000011")
	o := testOrder(t, p, "00000000-0000-4000-8000-000000000012", time.Now().UTC().Truncate(time.Microsecond))
	if err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error {
		if err := r.Products.Create(ctx, p); err != nil {
			return err
		}
		if err := r.Inventory.Create(ctx, mustInventory(t, p.ID(), 4)); err != nil {
			return err
		}
		return r.Orders.Create(ctx, o)
	}); err != nil {
		t.Fatal(err)
	}
	changedProduct := p
	if err := changedProduct.ChangeDetails("Cuaderno actualizado", "Edición nueva"); err != nil {
		t.Fatal(err)
	}
	if err := changedProduct.ChangePrice(999); err != nil {
		t.Fatal(err)
	}
	if err := repo.Products.Update(ctx, changedProduct); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Orders.FindByID(ctx, o.ID())
	if err != nil || len(got.Items()) != 1 || got.TotalCents() != 250 || got.Items()[0].Description() != p.Name() || got.Items()[0].UnitPriceCents() != p.PriceCents() {
		t.Fatalf("order snapshot = %+v, %v", got, err)
	}
	listedOrders, err := repo.Orders.List(ctx)
	if err != nil || len(listedOrders) != 1 || listedOrders[0].ID() != o.ID() {
		t.Fatalf("order list = %v, %v", listedOrders, err)
	}
	pendingLine := got.Items()[0]
	pendingSaleItem, err := sale.NewSaleItem(pendingLine.ProductID(), pendingLine.Description(), pendingLine.Quantity(), pendingLine.UnitPriceCents(), pendingLine.LineTotalCents())
	if err != nil {
		t.Fatal(err)
	}
	pendingSale, err := sale.Reconstitute("00000000-0000-4000-8000-000000000019", o.ID(), []sale.SaleItem{pendingSaleItem}, got.TotalCents(), got.CreatedAt().Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Sales.Create(ctx, pendingSale); !errors.Is(err, sale.ErrOrderNotCompleted) {
		t.Fatalf("pending order sale error = %v", err)
	}
	completed := got
	if err := completed.Complete(got.CreatedAt().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	saleValue, err := sale.NewFromCompletedOrder("00000000-0000-4000-8000-000000000013", completed, completed.CreatedAt().Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback completion and sale")
	if err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error {
		if err := r.Orders.Transition(ctx, order.Pending, completed); err != nil {
			return err
		}
		if err := r.Sales.Create(ctx, saleValue); err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatalf("combined rollback error = %v", err)
	}
	stillPending, err := repo.Orders.FindByID(ctx, o.ID())
	if err != nil || stillPending.Status() != order.Pending {
		t.Fatalf("order state after rollback = %v, %v", stillPending.Status(), err)
	}
	if _, err := repo.Sales.FindByOrderID(ctx, o.ID()); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("sale survived combined rollback: %v", err)
	}
	if err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error {
		if err := r.Orders.Transition(ctx, order.Pending, completed); err != nil {
			return err
		}
		return r.Sales.Create(ctx, saleValue)
	}); err != nil {
		t.Fatal(err)
	}
	if err := repo.Orders.Transition(ctx, order.Pending, completed); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("stale transition error = %v", err)
	}
	byID, err := repo.Sales.FindByID(ctx, saleValue.ID())
	if err != nil || len(byID.Items()) != 1 || byID.Items()[0].Description() != p.Name() {
		t.Fatalf("sale snapshot = %v, %v", byID, err)
	}
	listedSales, err := repo.Sales.List(ctx)
	if err != nil || len(listedSales) != 1 {
		t.Fatalf("sales list = %v, %v", listedSales, err)
	}
	if _, err := repo.Sales.FindByOrderID(ctx, o.ID()); err != nil {
		t.Fatal(err)
	}
	duplicate, err := sale.NewFromCompletedOrder("00000000-0000-4000-8000-000000000014", completed, completed.CreatedAt().Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Sales.Create(ctx, duplicate); !errors.Is(err, sale.ErrDuplicateSale) {
		t.Fatalf("duplicate sale error = %v", err)
	}
}

func TestSQLiteTransactionRollbackAndSharedRepositories(t *testing.T) {
	_, tx, repo := database(t)
	ctx := context.Background()
	p := testProduct(t, "00000000-0000-4000-8000-000000000021")
	rollback := errors.New("force rollback")
	err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error {
		if err := r.Products.Create(ctx, p); err != nil {
			return err
		}
		if err := r.Inventory.Create(ctx, mustInventory(t, p.ID(), 1)); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("rollback error = %v", err)
	}
	if _, err := repo.Products.FindByID(ctx, p.ID()); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("product survived rollback: %v", err)
	}
}

func TestTransactorDoesNotInvokeCallbackForCancelledContext(t *testing.T) {
	_, tx, _ := database(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	err := tx.WithinTransaction(ctx, func(ports.TransactionRepositories) error { called = true; return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled transaction error = %v", err)
	}
	if called {
		t.Fatal("transaction callback ran after context cancellation")
	}
}

func TestSQLitePendingOrderCanOnlyBeCancelledOnce(t *testing.T) {
	_, tx, repo := database(t)
	ctx := context.Background()
	p := testProduct(t, "00000000-0000-4000-8000-000000000041")
	o := testOrder(t, p, "00000000-0000-4000-8000-000000000042", time.Now().UTC().Truncate(time.Microsecond))
	if err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error {
		if err := r.Products.Create(ctx, p); err != nil {
			return err
		}
		return r.Orders.Create(ctx, o)
	}); err != nil {
		t.Fatal(err)
	}
	cancelled := o
	if err := cancelled.Cancel(o.CreatedAt().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := repo.Orders.Transition(ctx, order.Pending, cancelled); err != nil {
		t.Fatal(err)
	}
	if err := repo.Orders.Transition(ctx, order.Pending, cancelled); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("repeat cancellation error = %v", err)
	}
	got, err := repo.Orders.FindByID(ctx, o.ID())
	if err != nil || got.Status() != order.Cancelled {
		t.Fatalf("cancelled order = %v, %v", got.Status(), err)
	}
}

func TestSQLiteAdminAndSessionPersistence(t *testing.T) {
	db, tx, repo := database(t)
	ctx := context.Background()
	a, err := admin.NewAdmin("00000000-0000-4000-8000-000000000031", "owner", []byte("$2a$hash"))
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.WithinTransaction(ctx, func(r ports.TransactionRepositories) error { return r.Admins.CreateInitial(ctx, a) }); err != nil {
		t.Fatal(err)
	}
	if err := repo.Admins.CreateInitial(ctx, a); !errors.Is(err, admin.ErrAdminAlreadyExists) {
		t.Fatalf("second initial admin error = %v", err)
	}
	got, err := repo.Admins.FindByUsername(ctx, "OWNER")
	if err != nil || string(got.PasswordHash()) != "$2a$hash" {
		t.Fatalf("admin lookup = %v, %v", got.Username(), err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	session, err := admin.NewSession("sha256:hashed-token", "00000000-0000-4000-8000-000000000031", "csrf-value", now)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Sessions.Save(ctx, session); err != nil {
		t.Fatal(err)
	}
	var sessionRowID, storedHash string
	if err := db.QueryRowContext(ctx, `SELECT id,id_hash FROM sessions WHERE id_hash=?`, session.IDHash()).Scan(&sessionRowID, &storedHash); err != nil {
		t.Fatal(err)
	}
	if sessionRowID == session.IDHash() || storedHash != session.IDHash() || len(sessionRowID) != 36 {
		t.Fatalf("session persisted IDs/hash unexpectedly: %q / %q", sessionRowID, storedHash)
	}
	if err := repo.Sessions.Save(ctx, session); !errors.Is(err, ports.ErrConflict) {
		t.Fatalf("duplicate session hash error = %v", err)
	}
	gotSession, err := repo.Sessions.FindByHash(ctx, session.IDHash())
	if err != nil || !gotSession.ExpiresAt().Equal(session.ExpiresAt()) {
		t.Fatalf("session round trip = %v", err)
	}
	if err := gotSession.EnsureActiveAt(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := repo.Sessions.DeleteExpired(ctx, session.ExpiresAt()); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Sessions.FindByHash(ctx, session.IDHash()); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("expired session remains: %v", err)
	}
	if err := repo.Sessions.Save(ctx, session); err != nil {
		t.Fatal(err)
	}
	if err := repo.Sessions.DeleteByHash(ctx, session.IDHash()); err != nil {
		t.Fatal(err)
	}
	if err := repo.Sessions.DeleteByHash(ctx, session.IDHash()); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing session deletion error = %v", err)
	}
}

func TestSQLiteInitialAdminIsUniqueAcrossConcurrentInitialization(t *testing.T) {
	_, _, repo := database(t)
	service := services.NewAdminService(repo.Admins)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, username := range []string{"first", "second"} {
		wg.Add(1)
		go func(username string) {
			defer wg.Done()
			<-start
			_, err := service.CreateInitial(context.Background(), services.CreateAdminInput{Username: username, Password: "temporary-test-password"})
			results <- err
		}(username)
	}
	close(start)
	wg.Wait()
	close(results)

	succeeded, duplicates := 0, 0
	for err := range results {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, admin.ErrAdminAlreadyExists):
			duplicates++
		default:
			t.Fatalf("concurrent initialization error=%v", err)
		}
	}
	if succeeded != 1 || duplicates != 1 {
		t.Fatalf("concurrent results: successful=%d duplicates=%d", succeeded, duplicates)
	}
}

func testProduct(t *testing.T, id string) product.Product {
	t.Helper()
	p, err := product.NewProduct(product.ID(id), "Cuaderno", "A5", 125)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func mustInventory(t *testing.T, id product.ID, n int64) inventory.InventoryItem {
	t.Helper()
	v, err := inventory.NewInventoryItem(id, n)
	if err != nil {
		t.Fatal(err)
	}
	return v
}
func testOrder(t *testing.T, p product.Product, id string, created time.Time) order.Order {
	t.Helper()
	c, err := order.NewCustomerInfo("Cliente", "0999999999", "")
	if err != nil {
		t.Fatal(err)
	}
	d, err := order.NewDeliveryInfo(order.Pickup)
	if err != nil {
		t.Fatal(err)
	}
	item, err := order.NewOrderItem(p.ID(), p.Name(), 2, p.PriceCents())
	if err != nil {
		t.Fatal(err)
	}
	o, err := order.NewOrder(order.ID(id), c, d, []order.OrderItem{item}, created)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
