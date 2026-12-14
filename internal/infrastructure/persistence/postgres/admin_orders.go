package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
)

func (r *OrderRepository) ListAll(ctx context.Context) ([]order.Order, error) {
	return r.list(ctx, nil)
}
func (r *OrderRepository) GetAny(ctx context.Context, code string) (order.Details, error) {
	return r.get(ctx, nil, code)
}

func (r *OrderRepository) Options(ctx context.Context) (order.Options, error) {
	var choices order.Options
	customers, err := r.db.QueryContext(ctx, `SELECT email FROM users WHERE role='customer' ORDER BY email`)
	if err != nil {
		return choices, err
	}
	defer customers.Close()
	for customers.Next() {
		var email string
		if err := customers.Scan(&email); err != nil {
			return choices, err
		}
		choices.Customers = append(choices.Customers, email)
	}
	if err := customers.Err(); err != nil {
		return choices, err
	}

	rows, err := r.db.QueryContext(ctx, `SELECT business_id,name,price_ht_cents,vat_rate_basis_points,stock
        FROM products WHERE is_active AND stock>0 ORDER BY name,business_id`)
	if err != nil {
		return choices, err
	}
	defer rows.Close()
	for rows.Next() {
		var p order.ProductChoice
		var ht int64
		var vat int
		if err := rows.Scan(&p.Code, &p.Name, &ht, &vat, &p.Stock); err != nil {
			return choices, err
		}
		p.PriceTTC, err = order.PriceTTC(ht, vat)
		if err != nil {
			return choices, err
		}
		choices.Products = append(choices.Products, p)
	}
	return choices, rows.Err()
}

func (r *OrderRepository) Create(ctx context.Context, actor, email string, selection []order.Selection) (order.Order, error) {
	o := order.Order{Status: order.Pending, CreatedByAdminID: &actor}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return o, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT id,email FROM users WHERE lower(email)=lower($1)
        AND role='customer' FOR SHARE`, email).Scan(&o.UserID, &o.CustomerEmail)
	if errors.Is(err, sql.ErrNoRows) {
		return o, order.ErrCustomer
	}
	if err != nil {
		return o, err
	}
	codes := make([]string, len(selection))
	quantities := make([]int32, len(selection))
	for i, item := range selection {
		codes[i] = item.Code
		quantities[i] = int32(item.Quantity)
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id,p.name,p.price_ht_cents,p.vat_rate_basis_points,p.stock,
        p.is_active,s.quantity,p.business_id FROM products p
        JOIN unnest($1::text[],$2::integer[]) s(code,quantity) ON p.business_id=s.code
        ORDER BY p.id FOR UPDATE OF p`, codes, quantities)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	var items []order.OrderItem
	for rows.Next() {
		item, err := scanProduct(rows)
		if err != nil {
			return o, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return o, err
	}
	if len(items) != len(selection) {
		return o, order.ErrUnavailable
	}
	o, err = createOrder(ctx, tx, o, items, actor)
	if err != nil {
		return o, err
	}
	return o, tx.Commit()
}
