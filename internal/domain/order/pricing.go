package order

import (
	"crypto/rand"
	"errors"
	"math"
	"math/big"
)

const (
	Pending   = "pending"
	Paid      = "paid"
	Shipping  = "shipping"
	Delivered = "delivered"
	Cancelled = "cancelled"
)

var (
	ErrEmpty         = errors.New("aucun article à commander")
	ErrUnavailable   = errors.New("produit indisponible ou stock insuffisant")
	ErrInvalidAmount = errors.New("montant ou quantité invalide")
)

func NewCode() (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	code := make([]byte, 6)
	limit := big.NewInt(int64(len(alphabet)))
	for i := range code {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		code[i] = alphabet[n.Int64()]
	}
	return "CMD-" + string(code), nil
}

func PriceTTC(ht int64, vat int) (int64, error) {
	if ht < 0 || vat < 0 || vat > math.MaxInt32 {
		return 0, ErrInvalidAmount
	}
	rate := 10000 + int64(vat)
	if ht > (math.MaxInt64-5000)/rate {
		return 0, ErrInvalidAmount
	}
	return (ht*rate + 5000) / 10000, nil
}

func Total(items []OrderItem) (int64, error) {
	if len(items) == 0 {
		return 0, ErrEmpty
	}
	var total int64
	for _, item := range items {
		if item.Quantity <= 0 || item.Quantity > math.MaxInt32 || item.UnitPriceTTCCents < 0 ||
			item.UnitPriceTTCCents > (math.MaxInt64-total)/int64(item.Quantity) {
			return 0, ErrInvalidAmount
		}
		total += item.UnitPriceTTCCents * int64(item.Quantity)
	}
	return total, nil
}
