package postgres

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
)

func (r *OrderRepository) ChangeStatus(ctx context.Context, actor, code, status string, reason *string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id, old string
	err = tx.QueryRowContext(ctx, `SELECT id,status FROM orders WHERE business_id=$1 FOR UPDATE`, code).Scan(&id, &old)
	if errors.Is(err, sql.ErrNoRows) {
		return order.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !slices.Contains(order.Next(old), status) {
		return order.ErrTransition
	}
	if status == order.Cancelled {
		_, err = tx.ExecContext(ctx, `UPDATE products p SET stock=p.stock+i.quantity
            FROM order_items i WHERE i.order_id=$1 AND p.id=i.product_id`, id)
		if err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE orders SET status=$2,cancellation_reason=$3 WHERE id=$1`, id, status, reason)
	if err != nil {
		return err
	}
	if err := addStatus(ctx, tx, id, actor, &old, status, reason); err != nil {
		return err
	}
	return tx.Commit()
}
