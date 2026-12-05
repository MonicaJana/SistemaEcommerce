package repositories

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
)

func (r orderRepo) Create(ctx context.Context, value order.Order) error {
	c := value.Customer()
	completed, _ := value.CompletedAt()
	cancelled, _ := value.CancelledAt()
	var completedArg, cancelledArg any
	if !completed.IsZero() {
		completedArg = timeText(completed)
	}
	if !cancelled.IsZero() {
		cancelledArg = timeText(cancelled)
	}
	_, err := r.q.ExecContext(ctx, `INSERT INTO orders(id,customer_name,customer_phone,customer_email,delivery_method,status,total_cents,created_at,completed_at,cancelled_at) VALUES(?,?,?,?,?,?,?,?,?,?)`, value.ID(), c.Name(), c.Phone(), c.Email(), value.Delivery().Method(), value.Status(), value.TotalCents(), timeText(value.CreatedAt()), completedArg, cancelledArg)
	if isUniqueConstraint(err) {
		return fmt.Errorf("create order: %w: %v", ports.ErrConflict, err)
	}
	if isForeignKeyConstraint(err) {
		return ports.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("create order: %w", err)
	}
	for _, item := range value.Items() {
		if _, err := r.q.ExecContext(ctx, `INSERT INTO order_items(order_id,product_id,description,quantity,unit_price_cents,line_total_cents) VALUES(?,?,?,?,?,?)`, value.ID(), item.ProductID(), item.Description(), item.Quantity(), item.UnitPriceCents(), item.LineTotalCents()); err != nil {
			if isForeignKeyConstraint(err) {
				return ports.ErrNotFound
			}
			return fmt.Errorf("create order item: %w", err)
		}
	}
	return nil
}
func (r orderRepo) FindByID(ctx context.Context, id order.ID) (order.Order, error) {
	return readOrder(ctx, r.q, id)
}
func (r orderRepo) List(ctx context.Context) ([]order.Order, error) {
	rows, err := r.q.QueryContext(ctx, `SELECT id FROM orders ORDER BY created_at DESC,id`)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()
	ids := []order.ID{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan order id: %w", err)
		}
		ids = append(ids, order.ID(id))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate orders: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close order IDs: %w", err)
	}
	out := make([]order.Order, 0, len(ids))
	for _, id := range ids {
		value, err := readOrder(ctx, r.q, id)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
	}
	return out, nil
}
func (r orderRepo) Transition(ctx context.Context, expected order.Status, updated order.Order) error {
	if expected != order.Pending || (updated.Status() != order.Completed && updated.Status() != order.Cancelled) {
		return order.ErrInvalidTransition
	}
	completed, _ := updated.CompletedAt()
	cancelled, _ := updated.CancelledAt()
	var completedArg, cancelledArg any
	if !completed.IsZero() {
		completedArg = timeText(completed)
	}
	if !cancelled.IsZero() {
		cancelledArg = timeText(cancelled)
	}
	res, err := r.q.ExecContext(ctx, `UPDATE orders SET status=?,completed_at=?,cancelled_at=? WHERE id=? AND status=?`, updated.Status(), completedArg, cancelledArg, updated.ID(), expected)
	if err != nil {
		return fmt.Errorf("transition order: %w", err)
	}
	count, e := res.RowsAffected()
	if e != nil {
		return fmt.Errorf("transition order rows affected: %w", e)
	}
	if count == 1 {
		return nil
	}
	var exists int
	e = r.q.QueryRowContext(ctx, `SELECT 1 FROM orders WHERE id=?`, updated.ID()).Scan(&exists)
	if errors.Is(e, sql.ErrNoRows) {
		return ports.ErrNotFound
	}
	if e != nil {
		return fmt.Errorf("check order after transition: %w", e)
	}
	return ports.ErrConflict
}

func readOrder(ctx context.Context, q executor, id order.ID) (order.Order, error) {
	var rawID, name, phone, email, method, status, created string
	var total int64
	var completedRaw, cancelledRaw sql.NullString
	err := q.QueryRowContext(ctx, `SELECT id,customer_name,customer_phone,customer_email,delivery_method,status,total_cents,created_at,completed_at,cancelled_at FROM orders WHERE id=?`, id).Scan(&rawID, &name, &phone, &email, &method, &status, &total, &created, &completedRaw, &cancelledRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, ports.ErrNotFound
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("read order: %w", err)
	}
	createdAt, err := parseTime(created)
	if err != nil {
		return order.Order{}, fmt.Errorf("parse order creation time: %w", err)
	}
	customer, err := order.NewCustomerInfo(name, phone, email)
	if err != nil {
		return order.Order{}, fmt.Errorf("reconstitute order customer: %w", err)
	}
	delivery, err := order.NewDeliveryInfo(order.DeliveryMethod(method))
	if err != nil {
		return order.Order{}, fmt.Errorf("reconstitute order delivery: %w", err)
	}
	rows, err := q.QueryContext(ctx, `SELECT product_id,description,quantity,unit_price_cents,line_total_cents FROM order_items WHERE order_id=? ORDER BY product_id`, id)
	if err != nil {
		return order.Order{}, fmt.Errorf("read order items: %w", err)
	}
	items := []order.OrderItem{}
	for rows.Next() {
		var pid, desc string
		var quantity, price, lineTotal int64
		if err := rows.Scan(&pid, &desc, &quantity, &price, &lineTotal); err != nil {
			rows.Close()
			return order.Order{}, fmt.Errorf("scan order item: %w", err)
		}
		item, e := order.NewOrderItem(product.ID(pid), desc, quantity, price)
		if e != nil {
			rows.Close()
			return order.Order{}, fmt.Errorf("reconstitute order item: %w", e)
		}
		if item.LineTotalCents() != lineTotal {
			rows.Close()
			return order.Order{}, fmt.Errorf("reconstitute order item: stored line total mismatch")
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return order.Order{}, fmt.Errorf("iterate order items: %w", err)
	}
	if err := rows.Close(); err != nil {
		return order.Order{}, fmt.Errorf("close order items: %w", err)
	}
	value, err := order.NewOrder(order.ID(rawID), customer, delivery, items, createdAt)
	if err != nil {
		return order.Order{}, fmt.Errorf("reconstitute order: %w", err)
	}
	if value.TotalCents() != total {
		return order.Order{}, fmt.Errorf("reconstitute order: stored total mismatch")
	}
	switch order.Status(status) {
	case order.Pending:
	case order.Completed:
		at, e := parseTime(completedRaw.String)
		if e != nil {
			return order.Order{}, fmt.Errorf("parse order completion time: %w", e)
		}
		if err := value.Complete(at); err != nil {
			return order.Order{}, fmt.Errorf("reconstitute order completion: %w", err)
		}
	case order.Cancelled:
		at, e := parseTime(cancelledRaw.String)
		if e != nil {
			return order.Order{}, fmt.Errorf("parse order cancellation time: %w", e)
		}
		if err := value.Cancel(at); err != nil {
			return order.Order{}, fmt.Errorf("reconstitute order cancellation: %w", err)
		}
	default:
		return order.Order{}, fmt.Errorf("reconstitute order: unknown status %q", status)
	}
	return value, nil
}
