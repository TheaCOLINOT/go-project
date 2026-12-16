package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
)

type OrderRepository struct {
	db *sql.DB
}

func NewOrderRepository(db *sql.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

const orderQuery = `SELECT o.id, o.business_id, o.user_id, u.email, o.status,
    o.total_ttc_cents, o.cancellation_reason, o.created_at
    FROM orders o JOIN users u ON u.id = o.user_id
    WHERE ($1::uuid IS NULL OR o.user_id = $1)`

func scanOrder(row rowScanner) (order.Order, error) {
	var o order.Order
	err := row.Scan(&o.ID, &o.BusinessID, &o.UserID, &o.CustomerEmail, &o.Status,
		&o.TotalTTCCents, &o.CancellationReason, &o.CreatedAt)
	return o, err
}

func (r *OrderRepository) List(ctx context.Context, customerID string) ([]order.Order, error) {
	return r.list(ctx, &customerID)
}

func (r *OrderRepository) list(ctx context.Context, customerID *string) ([]order.Order, error) {
	rows, err := r.db.QueryContext(ctx, orderQuery+` ORDER BY o.created_at DESC, o.id`, customerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var orders []order.Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

func (r *OrderRepository) Get(ctx context.Context, customerID, code string) (order.Details, error) {
	return r.get(ctx, &customerID, code)
}

func (r *OrderRepository) get(ctx context.Context, customerID *string, code string) (order.Details, error) {
	var d order.Details
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return d, err
	}
	defer tx.Rollback()

	d.Order, err = scanOrder(tx.QueryRowContext(ctx, orderQuery+` AND o.business_id = $2`, customerID, code))
	if errors.Is(err, sql.ErrNoRows) {
		return d, order.ErrNotFound
	}
	if err != nil {
		return d, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT product_name_snapshot,quantity,unit_price_ht_cents,
        vat_rate_basis_points,unit_price_ttc_cents FROM order_items
        WHERE order_id=$1 ORDER BY product_name_snapshot, product_id`, d.ID)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var i order.OrderItem
		if err := rows.Scan(&i.ProductNameSnapshot, &i.Quantity, &i.UnitPriceHTCents,
			&i.VATRateBasisPoints, &i.UnitPriceTTCCents); err != nil {
			return d, err
		}
		d.Items = append(d.Items, i)
	}
	if err := rows.Err(); err != nil {
		return d, err
	}

	changes, err := tx.QueryContext(ctx, `SELECT new_status, reason, changed_at
        FROM order_status_history WHERE order_id=$1 ORDER BY changed_at,id`, d.ID)
	if err != nil {
		return d, err
	}
	defer changes.Close()
	for changes.Next() {
		var c order.OrderStatusHistory
		if err := changes.Scan(&c.NewStatus, &c.Reason, &c.ChangedAt); err != nil {
			return d, err
		}
		d.History = append(d.History, c)
	}
	if err := changes.Err(); err != nil {
		return d, err
	}
	return d, tx.Commit()
}
