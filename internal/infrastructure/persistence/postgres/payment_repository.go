package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
	"github.com/TheaCOLINOT/go-project/internal/domain/payment"
)

type PaymentRepository struct{ db *sql.DB }

func NewPaymentRepository(db *sql.DB) *PaymentRepository {
	return &PaymentRepository{db: db}
}

func (r *PaymentRepository) Preview(ctx context.Context, userID string) (payment.Preview, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return payment.Preview{}, err
	}
	defer tx.Rollback()
	preview, err := readCart(ctx, tx, userID, false)
	if err != nil {
		return payment.Preview{}, err
	}
	return preview, tx.Commit()
}

func readCart(ctx context.Context, tx *sql.Tx, userID string, lock bool) (payment.Preview, error) {
	var preview payment.Preview
	var id, code string
	cartQuery := `SELECT id,business_id FROM carts WHERE user_id=$1`
	itemsQuery := `SELECT p.id,p.name,p.price_ht_cents,p.vat_rate_basis_points,p.stock,p.is_active,ci.quantity,ci.id
        FROM cart_items ci JOIN products p ON p.id=ci.product_id
        WHERE ci.cart_id=$1 ORDER BY p.id`
	if lock {
		cartQuery += " FOR UPDATE"
		itemsQuery += " FOR UPDATE OF p, ci"
	}
	err := tx.QueryRowContext(ctx, cartQuery, userID).Scan(&id, &code)
	if errors.Is(err, sql.ErrNoRows) {
		return preview, order.ErrEmpty
	}
	if err != nil {
		return preview, err
	}
	rows, err := tx.QueryContext(ctx, itemsQuery, id)
	if err != nil {
		return preview, err
	}
	defer rows.Close()
	var items []order.OrderItem
	for rows.Next() {
		item, err := scanProduct(rows)
		if err != nil {
			return preview, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return preview, err
	}
	return payment.NewPreview(code, items)
}

func (r *PaymentRepository) Checkout(ctx context.Context, userID, version string) (order.Order, error) {
	var o order.Order
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return o, err
	}
	defer tx.Rollback()
	preview, err := readCart(ctx, tx, userID, true)
	if err != nil {
		return o, err
	}
	if preview.Version != version {
		return o, payment.ErrCartChanged
	}
	o, err = createOrder(ctx, tx, order.Order{UserID: userID, Status: order.Paid}, preview.Items, userID)
	if err != nil {
		return o, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO payments(order_id,status,method,amount_cents,simulated_reference)
        VALUES ($1,'paid','simulated_card',$2,$3)`, o.ID, o.TotalTTCCents, "SIM-"+o.BusinessID)
	if err != nil {
		return o, err
	}
	_, err = tx.ExecContext(ctx, `DELETE FROM cart_items WHERE cart_id=(SELECT id FROM carts WHERE user_id=$1)`, userID)
	if err != nil {
		return o, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE carts SET updated_at=clock_timestamp() WHERE user_id=$1`, userID)
	if err != nil {
		return o, err
	}
	return o, tx.Commit()
}
