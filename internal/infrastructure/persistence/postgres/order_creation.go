package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
)

func createOrder(ctx context.Context, tx *sql.Tx, o order.Order, items []order.OrderItem, actor string) (order.Order, error) {
	total, err := order.Total(items)
	if err != nil {
		return o, err
	}
	o.TotalTTCCents = total
	for attempt := 0; attempt < 3; attempt++ {
		o.BusinessID, err = order.NewCode()
		if err != nil {
			return o, err
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO orders
            (business_id,user_id,created_by_admin_id,status,total_ttc_cents)
            VALUES ($1,$2,$3,$4,$5) ON CONFLICT (business_id) DO NOTHING
            RETURNING id,created_at`, o.BusinessID, o.UserID, o.CreatedByAdminID, o.Status, total).Scan(&o.ID, &o.CreatedAt)
		if !errors.Is(err, sql.ErrNoRows) {
			break
		}
	}
	if err != nil {
		return o, err
	}
	for _, i := range items {
		result, err := tx.ExecContext(ctx, `UPDATE products SET stock=stock-$2
            WHERE id=$1 AND is_active AND stock >= $2`, i.ProductID, i.Quantity)
		if err != nil {
			return o, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return o, err
		}
		if count != 1 {
			return o, order.ErrUnavailable
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO order_items
            (order_id,product_id,product_name_snapshot,quantity,unit_price_ht_cents,vat_rate_basis_points,unit_price_ttc_cents)
            VALUES ($1,$2,$3,$4,$5,$6,$7)`, o.ID, i.ProductID, i.ProductNameSnapshot, i.Quantity,
			i.UnitPriceHTCents, i.VATRateBasisPoints, i.UnitPriceTTCCents)
		if err != nil {
			return o, err
		}
	}
	err = addStatus(ctx, tx, o.ID, actor, nil, o.Status, nil)
	return o, err
}

func addStatus(ctx context.Context, tx *sql.Tx, id, actor string, old *string, status string, reason *string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO order_status_history
        (order_id,changed_by_user_id,old_status,new_status,reason,changed_at)
        VALUES ($1,$2,$3,$4,$5,clock_timestamp())`, id, actor, old, status, reason)
	return err
}

func scanProduct(row rowScanner) (order.OrderItem, error) {
	var item order.OrderItem
	var active bool
	var stock int
	err := row.Scan(&item.ProductID, &item.ProductNameSnapshot, &item.UnitPriceHTCents,
		&item.VATRateBasisPoints, &stock, &active, &item.Quantity, &item.ID)
	if err != nil {
		return item, err
	}
	if !active || stock < item.Quantity {
		return item, order.ErrUnavailable
	}
	item.UnitPriceTTCCents, err = order.PriceTTC(item.UnitPriceHTCents, item.VATRateBasisPoints)
	return item, err
}
