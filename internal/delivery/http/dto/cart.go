package dto

// Cart contains current prices and availability, not reserved stock.
type Cart struct {
	ID            *string    `json:"id"`
	BusinessID    *string    `json:"business_id"`
	Items         []CartLine `json:"items"`
	TotalTTCCents int64      `json:"total_ttc_cents"`
}

// CartLine includes owner-scoped item ID and current product availability.
type CartLine struct {
	ID                 string `json:"id"`
	ProductID          string `json:"product_id"`
	ProductBusinessID  string `json:"product_business_id"`
	Name               string `json:"name"`
	Quantity           int    `json:"quantity"`
	UnitPriceHTCents   int64  `json:"unit_price_ht_cents"`
	VATRateBasisPoints int    `json:"vat_rate_basis_points"`
	UnitPriceTTCCents  int64  `json:"unit_price_ttc_cents"`
	SubtotalTTCCents   int64  `json:"subtotal_ttc_cents"`
	IsActive           bool   `json:"is_active"`
	Stock              int    `json:"stock"`
}
