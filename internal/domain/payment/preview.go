package payment

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
)

type Preview struct {
	CartCode string
	Items    []order.OrderItem
	Total    int64
	Version  string
}

func NewPreview(code string, items []order.OrderItem) (Preview, error) {
	total, err := order.Total(items)
	if err != nil {
		return Preview{}, err
	}
	data, err := json.Marshal(items)
	if err != nil {
		return Preview{}, err
	}
	hash := sha256.Sum256(append(data, code...))
	return Preview{CartCode: code, Items: items, Total: total, Version: hex.EncodeToString(hash[:])}, nil
}
