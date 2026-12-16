package dto

// Product is the public catalogue representation; amounts are integer cents.
type Product struct {
	ID                 string  `json:"id"`
	BusinessID         string  `json:"business_id"`
	CategoryID         string  `json:"category_id"`
	Name               string  `json:"name"`
	Description        *string `json:"description"`
	PriceHTCents       int64   `json:"price_ht_cents"`
	VATRateBasisPoints int     `json:"vat_rate_basis_points"`
	PriceTTCCents      int64   `json:"price_ttc_cents"`
	Stock              int     `json:"stock"`
	IsActive           bool    `json:"is_active"`
}

// CreateProduct distinguishes missing required numeric values from zero.
type CreateProduct struct {
	CategoryID         string  `json:"category_id"`
	Name               string  `json:"name"`
	Description        *string `json:"description"`
	PriceHTCents       *int64  `json:"price_ht_cents"`
	VATRateBasisPoints *int    `json:"vat_rate_basis_points"`
	Stock              *int    `json:"stock"`
}

// Category is shared reference data for catalogue and administrator forms.
type Category struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
}
