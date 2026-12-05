package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"sistemaecommerce/backend/internal/application/identity"
	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/admin"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
	"sistemaecommerce/backend/internal/domain/sale"
)

func (r saleRepo) Create(ctx context.Context, value sale.Sale) error {
	_, err := r.q.ExecContext(ctx, `INSERT INTO sales(id,order_id,total_cents,sold_at) VALUES(?,?,?,?)`, value.ID(), value.OrderID(), value.TotalCents(), timeText(value.SoldAt()))
	if sqliteCode(err) == 1811 {
		return fmt.Errorf("create sale: %w", sale.ErrOrderNotCompleted)
	}
	if isUniqueConstraint(err) {
		var exists int
		e := r.q.QueryRowContext(ctx, `SELECT 1 FROM sales WHERE order_id=?`, value.OrderID()).Scan(&exists)
		if e == nil {
			return fmt.Errorf("create sale: %w", sale.ErrDuplicateSale)
		}
		return fmt.Errorf("create sale: %w: %v", ports.ErrConflict, err)
	}
	if isForeignKeyConstraint(err) {
		return ports.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("create sale: %w", err)
	}
	for _, item := range value.Items() {
		if _, err := r.q.ExecContext(ctx, `INSERT INTO sale_items(sale_id,product_id,description,quantity,unit_price_cents,line_total_cents) VALUES(?,?,?,?,?,?)`, value.ID(), item.ProductID(), item.Description(), item.Quantity(), item.UnitPriceCents(), item.LineTotalCents()); err != nil {
			if isForeignKeyConstraint(err) {
				return ports.ErrNotFound
			}
			return fmt.Errorf("create sale item: %w", err)
		}
	}
	return nil
}
func (r saleRepo) FindByID(ctx context.Context, id sale.ID) (sale.Sale, error) {
	return r.readSale(ctx, id)
}
func (r saleRepo) FindByOrderID(ctx context.Context, id order.ID) (sale.Sale, error) {
	var sid string
	err := r.q.QueryRowContext(ctx, `SELECT id FROM sales WHERE order_id=?`, id).Scan(&sid)
	if errors.Is(err, sql.ErrNoRows) {
		return sale.Sale{}, ports.ErrNotFound
	}
	if err != nil {
		return sale.Sale{}, fmt.Errorf("find sale by order: %w", err)
	}
	return r.readSale(ctx, sale.ID(sid))
}
func (r saleRepo) List(ctx context.Context) ([]sale.Sale, error) {
	rows, err := r.q.QueryContext(ctx, `SELECT id FROM sales ORDER BY sold_at DESC,id`)
	if err != nil {
		return nil, fmt.Errorf("list sales: %w", err)
	}
	defer rows.Close()
	ids := []sale.ID{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan sale ID: %w", err)
		}
		ids = append(ids, sale.ID(id))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate sale IDs: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close sale IDs: %w", err)
	}
	values := make([]sale.Sale, 0, len(ids))
	for _, id := range ids {
		v, err := r.readSale(ctx, id)
		if err != nil {
			return nil, err
		}
		values = append(values, v)
	}
	return values, nil
}
func (r saleRepo) readSale(ctx context.Context, id sale.ID) (sale.Sale, error) {
	var orderID string
	var total int64
	var soldAtRaw string
	err := r.q.QueryRowContext(ctx, `SELECT order_id,total_cents,sold_at FROM sales WHERE id=?`, id).Scan(&orderID, &total, &soldAtRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return sale.Sale{}, ports.ErrNotFound
	}
	if err != nil {
		return sale.Sale{}, fmt.Errorf("read sale: %w", err)
	}
	soldAt, err := parseTime(soldAtRaw)
	if err != nil {
		return sale.Sale{}, fmt.Errorf("parse sale time: %w", err)
	}
	rows, err := r.q.QueryContext(ctx, `SELECT product_id,description,quantity,unit_price_cents,line_total_cents FROM sale_items WHERE sale_id=? ORDER BY product_id`, id)
	if err != nil {
		return sale.Sale{}, fmt.Errorf("read sale items: %w", err)
	}
	items := []sale.SaleItem{}
	for rows.Next() {
		var pid, description string
		var quantity, price, lineTotal int64
		if err := rows.Scan(&pid, &description, &quantity, &price, &lineTotal); err != nil {
			rows.Close()
			return sale.Sale{}, fmt.Errorf("scan sale item: %w", err)
		}
		item, err := sale.NewSaleItem(product.ID(pid), description, quantity, price, lineTotal)
		if err != nil {
			rows.Close()
			return sale.Sale{}, fmt.Errorf("reconstitute sale item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return sale.Sale{}, fmt.Errorf("iterate sale items: %w", err)
	}
	if err := rows.Close(); err != nil {
		return sale.Sale{}, fmt.Errorf("close sale items: %w", err)
	}
	value, err := sale.Reconstitute(id, order.ID(orderID), items, total, soldAt)
	if err != nil {
		return sale.Sale{}, fmt.Errorf("reconstitute sale: %w", err)
	}
	return value, nil
}

func (r adminRepo) FindByUsername(ctx context.Context, username string) (admin.Admin, error) {
	var id, user string
	var hash []byte
	var active int
	err := r.q.QueryRowContext(ctx, `SELECT id,username,password_hash,active FROM admins WHERE username=? COLLATE NOCASE`, username).Scan(&id, &user, &hash, &active)
	if errors.Is(err, sql.ErrNoRows) {
		return admin.Admin{}, ports.ErrNotFound
	}
	if err != nil {
		return admin.Admin{}, fmt.Errorf("find admin: %w", err)
	}
	value, err := admin.NewAdmin(admin.ID(id), user, hash)
	if err != nil {
		return admin.Admin{}, fmt.Errorf("reconstitute admin: %w", err)
	}
	if active == 0 {
		_ = value.Deactivate()
	}
	return value, nil
}
func (r adminRepo) CreateInitial(ctx context.Context, value admin.Admin) error {
	_, err := r.q.ExecContext(ctx, `INSERT INTO admins(id,username,password_hash,active) VALUES(?,?,?,?)`, value.ID(), value.Username(), value.PasswordHash(), boolInt(value.Active()))
	if isUniqueConstraint(err) {
		return fmt.Errorf("create initial admin: %w", admin.ErrAdminAlreadyExists)
	}
	if isForeignKeyConstraint(err) {
		return ports.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("create initial admin: %w", err)
	}
	return nil
}
func (r sessionRepo) Save(ctx context.Context, value admin.Session) error {
	rowID, err := identity.NewUUID()
	if err != nil {
		return fmt.Errorf("generate session row ID: %w", err)
	}
	_, err = r.q.ExecContext(ctx, `INSERT INTO sessions(id,id_hash,admin_id,csrf_token,created_at,expires_at) VALUES(?,?,?,?,?,?)`, rowID, value.IDHash(), value.AdminID(), value.CSRFToken(), timeText(value.CreatedAt()), timeText(value.ExpiresAt()))
	if isUniqueConstraint(err) {
		return fmt.Errorf("save session: %w", ports.ErrConflict)
	}
	if isForeignKeyConstraint(err) {
		return ports.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("save session: %w", err)
	}
	return nil
}
func (r sessionRepo) FindByHash(ctx context.Context, idHash string) (admin.Session, error) {
	var rowID, hash, csrf, createdRaw, expiresRaw string
	var adminID string
	err := r.q.QueryRowContext(ctx, `SELECT id,id_hash,admin_id,csrf_token,created_at,expires_at FROM sessions WHERE id_hash=?`, idHash).Scan(&rowID, &hash, &adminID, &csrf, &createdRaw, &expiresRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return admin.Session{}, ports.ErrNotFound
	}
	if err != nil {
		return admin.Session{}, fmt.Errorf("find session: %w", err)
	}
	created, err := parseTime(createdRaw)
	if err != nil {
		return admin.Session{}, fmt.Errorf("parse session creation time: %w", err)
	}
	expires, err := parseTime(expiresRaw)
	if err != nil {
		return admin.Session{}, fmt.Errorf("parse session expiry: %w", err)
	}
	value, err := admin.NewSession(hash, admin.ID(adminID), csrf, created)
	if err != nil {
		return admin.Session{}, fmt.Errorf("reconstitute session: %w", err)
	}
	if !value.ExpiresAt().Equal(expires) {
		return admin.Session{}, fmt.Errorf("reconstitute session: expiry mismatch")
	}
	return value, nil
}
func (r sessionRepo) DeleteByHash(ctx context.Context, idHash string) error {
	res, err := r.q.ExecContext(ctx, `DELETE FROM sessions WHERE id_hash=?`, idHash)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return requireOne(res, "delete session")
}
func (r sessionRepo) DeleteExpired(ctx context.Context, now time.Time) error {
	if now.IsZero() {
		return fmt.Errorf("delete expired sessions: zero time")
	}
	_, err := r.q.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at<=?`, timeText(now))
	if err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}
