package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/TheaCOLINOT/go-project/internal/domain/product"
	"github.com/jackc/pgx/v5/pgconn"
)

const productColumns = `id, business_id, category_id, name, description, price_ht_cents, vat_rate_basis_points, stock, is_active`

// ProductRepository implements catalogue persistence using a DB or shared Tx.
type ProductRepository struct{ db DBTX }

// NewProductRepository accepts either *sql.DB or *sql.Tx.
func NewProductRepository(db DBTX) *ProductRepository { return &ProductRepository{db: db} }

type scanner interface{ Scan(...any) error }

func scanCatalogueProduct(row scanner) (product.Product, error) {
	var p product.Product
	err := row.Scan(&p.ID, &p.BusinessID, &p.CategoryID, &p.Name, &p.Description, &p.PriceHTCents, &p.VATRateBasisPoints, &p.Stock, &p.IsActive)
	if errors.Is(err, sql.ErrNoRows) {
		return p, product.ErrNotFound
	}
	return p, err
}

// Create inserts a product and maps known database constraint errors.
func (r *ProductRepository) Create(ctx context.Context, p product.Product) (product.Product, error) {
	created, err := scanCatalogueProduct(r.db.QueryRowContext(ctx, `INSERT INTO products
		(business_id, category_id, name, description, price_ht_cents, vat_rate_basis_points, stock, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING `+productColumns,
		p.BusinessID, p.CategoryID, p.Name, p.Description, p.PriceHTCents, p.VATRateBasisPoints, p.Stock, p.IsActive))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23503":
			return created, product.ErrCategoryNotFound
		case "23505":
			return created, product.ErrDuplicateBusinessID
		}
	}
	if err != nil {
		return created, fmt.Errorf("create product: %w", err)
	}
	return created, nil
}

// FindByID also returns inactive products for internal stock checks.
func (r *ProductRepository) FindByID(ctx context.Context, id string) (product.Product, error) {
	p, err := scanCatalogueProduct(r.db.QueryRowContext(ctx, `SELECT `+productColumns+` FROM products WHERE id=$1`, id))
	if err != nil {
		return p, fmt.Errorf("find product: %w", err)
	}
	return p, nil
}

// List returns active products matching all filters in a stable order.
func (r *ProductRepository) List(ctx context.Context, f product.Filter) ([]product.Product, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	query := `SELECT ` + productColumns + ` FROM products WHERE is_active`
	args := []any{}
	add := func(condition string, value any) {
		args = append(args, value)
		query += " AND " + fmt.Sprintf(condition, len(args))
	}
	escape := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	if f.Name != "" {
		add(`name ILIKE $%d`, "%"+escape.Replace(f.Name)+"%")
	}
	if f.Description != "" {
		add(`description ILIKE $%d`, "%"+escape.Replace(f.Description)+"%")
	}
	if f.CategoryID != "" {
		add(`category_id=$%d`, f.CategoryID)
	}
	if f.MinHT != nil {
		add(`price_ht_cents >= $%d`, *f.MinHT)
	}
	if f.MaxHT != nil {
		add(`price_ht_cents <= $%d`, *f.MaxHT)
	}
	// NUMERIC avoids intermediate BIGINT overflow and uses the domain's half-up rounding.
	ttc := `(price_ht_cents::numeric + round(price_ht_cents::numeric * vat_rate_basis_points / 10000))`
	if f.MinTTC != nil {
		add(ttc+` >= $%d`, *f.MinTTC)
	}
	if f.MaxTTC != nil {
		add(ttc+` <= $%d`, *f.MaxTTC)
	}
	rows, err := r.db.QueryContext(ctx, query+` ORDER BY name, id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()
	result := []product.Product{}
	for rows.Next() {
		p, err := scanCatalogueProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

// Categories provides reference data for product creation and catalogue filters.
func (r *ProductRepository) Categories(ctx context.Context) ([]product.Category, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,name,description FROM categories ORDER BY name,id`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()
	result := []product.Category{}
	for rows.Next() {
		var c product.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Description); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
}
