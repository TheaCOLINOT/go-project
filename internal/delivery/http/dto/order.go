package dto

import "time"

type Order struct {
	Code      string    `json:"business_id"`
	Email     string    `json:"customer_email,omitempty"`
	Status    string    `json:"status"`
	Total     int64     `json:"total_ttc_cents"`
	CreatedAt time.Time `json:"created_at"`
	Reason    *string   `json:"cancellation_reason,omitempty"`
}

type Line struct {
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	PriceHT  int64  `json:"unit_price_ht_cents"`
	VAT      int    `json:"vat_rate_basis_points"`
	PriceTTC int64  `json:"unit_price_ttc_cents"`
}

type Change struct {
	Status string    `json:"status"`
	Reason *string   `json:"reason,omitempty"`
	At     time.Time `json:"changed_at"`
}

type OrderDetails struct {
	Order
	Items   []Line   `json:"items"`
	History []Change `json:"history"`
}
