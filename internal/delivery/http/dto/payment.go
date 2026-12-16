package dto

type Preview struct {
	CartCode string `json:"cart_business_id"`
	Items    []Line `json:"items"`
	Total    int64  `json:"total_ttc_cents"`
	Version  string `json:"version"`
}

type Payment struct {
	Version string `json:"version"`
	Number  string `json:"card_number"`
	Expiry  string `json:"expiry"`
	CVC     string `json:"cvc"`
}
