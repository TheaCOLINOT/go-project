package dto

type ProductChoice struct {
	Code  string `json:"business_id"`
	Name  string `json:"name"`
	Price int64  `json:"unit_price_ttc_cents"`
	Stock int    `json:"stock"`
}

type Options struct {
	Customers []string        `json:"customers"`
	Products  []ProductChoice `json:"products"`
}

type Selection struct {
	Code     string `json:"product_code"`
	Quantity int    `json:"quantity"`
}

type CreateOrder struct {
	Email string      `json:"customer_email"`
	Items []Selection `json:"items"`
}

type StatusUpdate struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}
