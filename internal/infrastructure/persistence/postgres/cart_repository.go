package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"

	"github.com/TheaCOLINOT/go-project/internal/domain/cart"
	"github.com/TheaCOLINOT/go-project/internal/domain/identifier"
)

// CartRepository serializes owner-scoped writes on the persistent cart row.
type CartRepository struct{ db *sql.DB }

// NewCartRepository creates PostgreSQL cart persistence.
func NewCartRepository(db *sql.DB) *CartRepository { return &CartRepository{db: db} }

func lockCart(ctx context.Context, tx *sql.Tx, user string, create bool) (cart.Cart, error) {
	if create {
		for attempt := 0; attempt < 3; attempt++ {
			id, err := identifier.NewBusiness("BSK")
			if err != nil {
				return cart.Cart{}, err
			}
			result, err := tx.ExecContext(ctx, `INSERT INTO carts(business_id,user_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, id, user)
			if err != nil {
				return cart.Cart{}, err
			}
			inserted, err := result.RowsAffected()
			if err != nil {
				return cart.Cart{}, err
			}
			if inserted == 1 {
				break
			}
			var existing cart.Cart
			err = tx.QueryRowContext(ctx, `SELECT id,business_id,user_id,updated_at FROM carts WHERE user_id=$1 FOR UPDATE`, user).Scan(&existing.ID, &existing.BusinessID, &existing.UserID, &existing.UpdatedAt)
			if err == nil {
				return existing, nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return cart.Cart{}, err
			}
			if attempt == 2 {
				return cart.Cart{}, fmt.Errorf("cart business ID retries exhausted")
			}
		}
	}
	var c cart.Cart
	err := tx.QueryRowContext(ctx, `SELECT id,business_id,user_id,updated_at FROM carts WHERE user_id=$1 FOR UPDATE`, user).Scan(&c.ID, &c.BusinessID, &c.UserID, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, cart.ErrNotFound
	}
	return c, err
}

func loadCart(ctx context.Context, tx *sql.Tx, user string) (cart.View, error) {
	v := cart.View{Items: []cart.Line{}}
	err := tx.QueryRowContext(ctx, `SELECT id,business_id,user_id,updated_at FROM carts WHERE user_id=$1`, user).Scan(&v.ID, &v.BusinessID, &v.UserID, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT i.id,i.business_id,i.cart_id,i.product_id,i.quantity,
	 p.id,p.business_id,p.category_id,p.name,p.description,p.price_ht_cents,p.vat_rate_basis_points,p.stock,p.is_active
	 FROM cart_items i JOIN products p ON p.id=i.product_id WHERE i.cart_id=$1 ORDER BY i.id`, v.ID)
	if err != nil {
		return v, err
	}
	defer rows.Close()
	for rows.Next() {
		var l cart.Line
		p := &l.Product
		if err := rows.Scan(&l.ID, &l.BusinessID, &l.CartID, &l.ProductID, &l.Quantity, &p.ID, &p.BusinessID, &p.CategoryID, &p.Name, &p.Description, &p.PriceHTCents, &p.VATRateBasisPoints, &p.Stock, &p.IsActive); err != nil {
			return v, err
		}
		v.Items = append(v.Items, l)
	}
	if err := rows.Err(); err != nil {
		return v, err
	}
	return v, v.Calculate()
}

// Get reads a consistent snapshot, including inactive/out-of-stock lines.
func (r *CartRepository) Get(ctx context.Context, user string) (cart.View, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return cart.View{}, err
	}
	defer tx.Rollback()
	v, err := loadCart(ctx, tx, user)
	if err != nil {
		return v, err
	}
	return v, tx.Commit()
}

// Add atomically increases an existing line or inserts a new one.
func (r *CartRepository) Add(ctx context.Context, user, productID string, quantity int) (cart.View, error) {
	return r.change(ctx, user, productID, quantity, true)
}

// Set atomically replaces a quantity while checking item ownership.
func (r *CartRepository) Set(ctx context.Context, user, itemID string, quantity int) (cart.View, error) {
	return r.change(ctx, user, itemID, quantity, false)
}

func (r *CartRepository) change(ctx context.Context, user, target string, quantity int, add bool) (cart.View, error) {
	if !cart.ValidQuantity(quantity) {
		return cart.View{}, cart.ErrInvalid
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return cart.View{}, err
	}
	defer tx.Rollback()
	c, err := lockCart(ctx, tx, user, add)
	if err != nil {
		return cart.View{}, err
	}
	productID := target
	if !add {
		err = tx.QueryRowContext(ctx, `SELECT product_id FROM cart_items WHERE id=$1 AND cart_id=$2`, target, c.ID).Scan(&productID)
		if errors.Is(err, sql.ErrNoRows) {
			return cart.View{}, cart.ErrNotFound
		}
		if err != nil {
			return cart.View{}, err
		}
	}
	p, err := scanCatalogueProduct(tx.QueryRowContext(ctx, `SELECT `+productColumns+` FROM products WHERE id=$1 FOR SHARE`, productID))
	if err != nil {
		return cart.View{}, err
	}
	if !p.IsActive {
		return cart.View{}, cart.ErrUnavailable
	}
	if add {
		var old int
		err = tx.QueryRowContext(ctx, `SELECT quantity FROM cart_items WHERE cart_id=$1 AND product_id=$2`, c.ID, productID).Scan(&old)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return cart.View{}, err
		}
		if int64(old)+int64(quantity) > math.MaxInt32 {
			return cart.View{}, cart.ErrInvalid
		}
		quantity += old
	}
	if quantity > p.Stock {
		return cart.View{}, cart.ErrStock
	}
	if add {
		id, err := identifier.NewBusiness("ITM")
		if err != nil {
			return cart.View{}, err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO cart_items(business_id,cart_id,product_id,quantity) VALUES($1,$2,$3,$4)
		 ON CONFLICT(cart_id,product_id) DO UPDATE SET quantity=EXCLUDED.quantity`, id, c.ID, productID, quantity)
		if err != nil {
			return cart.View{}, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE cart_items SET quantity=$1 WHERE id=$2 AND cart_id=$3`, quantity, target, c.ID); err != nil {
			return cart.View{}, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE carts SET updated_at=now() WHERE id=$1`, c.ID); err != nil {
		return cart.View{}, err
	}
	v, err := loadCart(ctx, tx, user)
	if err != nil {
		return v, err
	}
	return v, tx.Commit()
}

// Delete requires ownership but allows removal of unavailable products.
func (r *CartRepository) Delete(ctx context.Context, user, item string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	c, err := lockCart(ctx, tx, user, false)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM cart_items WHERE id=$1 AND cart_id=$2`, item, c.ID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return cart.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `UPDATE carts SET updated_at=now() WHERE id=$1`, c.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// LockForCheckout is P3's integration point: the caller owns the transaction.
// Call at READ COMMITTED; every writer must lock the cart before its products.
func (r *CartRepository) LockForCheckout(ctx context.Context, tx *sql.Tx, user string) (cart.View, error) {
	c, err := lockCart(ctx, tx, user, false)
	if errors.Is(err, cart.ErrNotFound) {
		return cart.View{}, cart.ErrEmpty
	}
	if err != nil {
		return cart.View{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.id FROM products p JOIN cart_items i ON i.product_id=p.id WHERE i.cart_id=$1 ORDER BY p.id FOR UPDATE OF p`, c.ID)
	if err != nil {
		return cart.View{}, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return cart.View{}, err
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return cart.View{}, err
	}
	v, err := loadCart(ctx, tx, user)
	if err != nil {
		return v, err
	}
	if len(v.Items) == 0 {
		return v, cart.ErrEmpty
	}
	for _, line := range v.Items {
		if !line.Product.IsActive {
			return v, cart.ErrUnavailable
		}
		if line.Quantity > line.Product.Stock {
			return v, cart.ErrStock
		}
	}
	return v, nil
}

// ClearInTransaction empties a cart previously locked with LockForCheckout.
// P3 commits only after its order/payment/stock writes succeed in the same tx.
func (r *CartRepository) ClearInTransaction(ctx context.Context, tx *sql.Tx, user string) error {
	if _, err := lockCart(ctx, tx, user, false); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM cart_items WHERE cart_id=(SELECT id FROM carts WHERE user_id=$1)`, user); err != nil {
		return fmt.Errorf("clear cart: %w", err)
	}
	_, err := tx.ExecContext(ctx, `UPDATE carts SET updated_at=now() WHERE user_id=$1`, user)
	return err
}
