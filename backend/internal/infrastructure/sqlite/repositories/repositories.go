package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/product"
)

// executor define las operaciones de base de datos que necesitan los repositorios.
// Permite utilizar tanto una conexión como una transacción SQL.
type executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type repositories struct{ q executor }
type productRepo struct{ *repositories }
type inventoryRepo struct{ *repositories }
type orderRepo struct{ *repositories }
type saleRepo struct{ *repositories }
type adminRepo struct{ *repositories }
type sessionRepo struct{ *repositories }

// NewRepositories crea los repositorios y los vincula con la conexión a la base de datos.
func NewRepositories(db *sql.DB) ports.TransactionRepositories { return newRepositories(db) }

// newRepositories construye los repositorios que implementan los puertos de persistencia.
// Todos utilizan el mismo ejecutor para trabajar sobre una conexión o transacción compartida.
func newRepositories(q executor) ports.TransactionRepositories {
	r := &repositories{q: q}
	return ports.TransactionRepositories{
		Products: productRepo{r}, Inventory: inventoryRepo{r}, Orders: orderRepo{r},
		Sales: saleRepo{r}, Admins: adminRepo{r}, Sessions: sessionRepo{r},
	}
}

func (r productRepo) FindByID(ctx context.Context, id product.ID) (product.Product, error) {
	return readProduct(ctx, r.q, "SELECT id,name,description,price_cents,active FROM products WHERE id=?", string(id))
}
func (r productRepo) List(ctx context.Context, q ports.ProductQuery) ([]product.Product, error) {
	if q.Offset < 0 {
		q.Offset = 0
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	query := `SELECT id,name,description,price_cents,active FROM products WHERE (? = '' OR lower(name) LIKE lower(?) ESCAPE '\' OR lower(description) LIKE lower(?) ESCAPE '\') AND (?=0 OR active=1) ORDER BY name,id LIMIT ? OFFSET ?`
	search := escapeLike(strings.TrimSpace(q.Search))
	pattern := ""
	if search != "" {
		pattern = "%" + search + "%"
	}
	rows, err := r.q.QueryContext(ctx, query, search, pattern, pattern, boolInt(q.ActiveOnly), q.Limit, q.Offset)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()
	values := []product.Product{}
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		values = append(values, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return values, nil
}
func (r productRepo) Create(ctx context.Context, p product.Product) error {
	_, err := r.q.ExecContext(ctx, `INSERT INTO products(id,name,description,price_cents,active) VALUES(?,?,?,?,?)`, p.ID(), p.Name(), p.Description(), p.PriceCents(), boolInt(p.Active()))
	if isUniqueConstraint(err) {
		return fmt.Errorf("create product: %w: %v", ports.ErrConflict, err)
	}
	if err != nil {
		return fmt.Errorf("create product: %w", err)
	}
	return nil
}
func (r productRepo) Update(ctx context.Context, p product.Product) error {
	result, err := r.q.ExecContext(ctx, `UPDATE products SET name=?,description=?,price_cents=?,active=? WHERE id=?`, p.Name(), p.Description(), p.PriceCents(), boolInt(p.Active()), p.ID())
	if err != nil {
		return fmt.Errorf("update product: %w", err)
	}
	return requireOne(result, "update product")
}
func readProduct(ctx context.Context, q executor, query string, args ...any) (product.Product, error) {
	var id, name, description string
	var cents int64
	var active int
	err := q.QueryRowContext(ctx, query, args...).Scan(&id, &name, &description, &cents, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return product.Product{}, ports.ErrNotFound
	}
	if err != nil {
		return product.Product{}, fmt.Errorf("read product: %w", err)
	}
	p, err := product.NewProduct(product.ID(id), name, description, cents)
	if err != nil {
		return product.Product{}, fmt.Errorf("reconstitute product: %w", err)
	}
	if active == 0 {
		_ = p.Deactivate()
	}
	return p, nil
}

type scanner interface{ Scan(...any) error }

func scanProduct(s scanner) (product.Product, error) {
	var id, name, description string
	var cents int64
	var active int
	if err := s.Scan(&id, &name, &description, &cents, &active); err != nil {
		return product.Product{}, err
	}
	p, err := product.NewProduct(product.ID(id), name, description, cents)
	if err != nil {
		return product.Product{}, err
	}
	if active == 0 {
		_ = p.Deactivate()
	}
	return p, nil
}

func (r inventoryRepo) FindByProductID(ctx context.Context, id product.ID) (inventory.InventoryItem, error) {
	var stock int64
	err := r.q.QueryRowContext(ctx, `SELECT stock FROM inventory WHERE product_id=?`, id).Scan(&stock)
	if errors.Is(err, sql.ErrNoRows) {
		return inventory.InventoryItem{}, ports.ErrNotFound
	}
	if err != nil {
		return inventory.InventoryItem{}, fmt.Errorf("find inventory: %w", err)
	}
	value, e := inventory.NewInventoryItem(id, stock)
	if e != nil {
		return inventory.InventoryItem{}, fmt.Errorf("reconstitute inventory: %w", e)
	}
	return value, nil
}
func (r inventoryRepo) Create(ctx context.Context, v inventory.InventoryItem) error {
	_, err := r.q.ExecContext(ctx, `INSERT INTO inventory(product_id,stock) VALUES(?,?)`, v.ProductID(), v.Stock())
	if isUniqueConstraint(err) {
		return fmt.Errorf("create inventory: %w: %v", ports.ErrConflict, err)
	}
	if isForeignKeyConstraint(err) {
		return ports.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("create inventory: %w", err)
	}
	return nil
}
func (r inventoryRepo) DecreaseIfEnough(ctx context.Context, id product.ID, n int64) error {
	if n <= 0 {
		return inventory.ErrInvalidQuantity
	}
	res, err := r.q.ExecContext(ctx, `UPDATE inventory SET stock=stock-? WHERE product_id=? AND stock>=?`, n, id, n)
	if err != nil {
		return fmt.Errorf("decrease inventory: %w", err)
	}
	count, e := res.RowsAffected()
	if e != nil {
		return fmt.Errorf("decrease inventory rows affected: %w", e)
	}
	if count == 1 {
		return nil
	}
	return r.inventoryZeroRows(ctx, id, inventory.ErrInsufficientStock)
}
func (r inventoryRepo) Increase(ctx context.Context, id product.ID, n int64) error {
	if n <= 0 {
		return inventory.ErrInvalidQuantity
	}
	res, err := r.q.ExecContext(ctx, `UPDATE inventory SET stock=stock+? WHERE product_id=? AND stock<=?`, n, id, int64(^uint64(0)>>1)-n)
	if err != nil {
		return fmt.Errorf("increase inventory: %w", err)
	}
	count, e := res.RowsAffected()
	if e != nil {
		return fmt.Errorf("increase inventory rows affected: %w", e)
	}
	if count == 1 {
		return nil
	}
	return r.inventoryZeroRows(ctx, id, inventory.ErrStockOverflow)
}
func (r inventoryRepo) AdjustDelta(ctx context.Context, id product.ID, delta int64) error {
	if delta == 0 {
		if _, err := r.FindByProductID(ctx, id); err != nil {
			return err
		}
		return nil
	}
	if delta > 0 {
		return r.Increase(ctx, id, delta)
	}
	if delta == (-1 << 63) {
		return r.inventoryZeroRows(ctx, id, inventory.ErrInsufficientStock)
	}
	return r.DecreaseIfEnough(ctx, id, -delta)
}
func (r inventoryRepo) inventoryZeroRows(ctx context.Context, id product.ID, otherwise error) error {
	var exists int
	err := r.q.QueryRowContext(ctx, `SELECT 1 FROM inventory WHERE product_id=?`, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return ports.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("check inventory row: %w", err)
	}
	return otherwise
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
func escapeLike(v string) string {
	v = strings.ReplaceAll(v, "\\", "\\\\")
	v = strings.ReplaceAll(v, "%", "\\%")
	return strings.ReplaceAll(v, "_", "\\_")
}
func requireOne(result sql.Result, op string) error {
	n, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("%s rows affected: %w", op, err)
	}
	if n == 0 {
		return ports.ErrNotFound
	}
	if n != 1 {
		return fmt.Errorf("%s: unexpected rows affected %d", op, n)
	}
	return nil
}
func sqliteCode(err error) int {
	var coded interface{ Code() int }
	if errors.As(err, &coded) {
		return coded.Code()
	}
	return 0
}
func isUniqueConstraint(err error) bool     { code := sqliteCode(err); return code == 1555 || code == 2067 }
func isForeignKeyConstraint(err error) bool { return sqliteCode(err) == 787 }
func timeText(v time.Time) string           { return v.UTC().Format("2006-01-02T15:04:05.000000000Z") }
func parseTime(v string) (time.Time, error) { return time.Parse(time.RFC3339Nano, v) }

var _ ports.ProductRepository = productRepo{}
var _ ports.InventoryRepository = inventoryRepo{}
var _ ports.OrderRepository = orderRepo{}
var _ ports.SaleRepository = saleRepo{}
var _ ports.AdminRepository = adminRepo{}
var _ ports.SessionRepository = sessionRepo{}
