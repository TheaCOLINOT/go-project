package product

import (
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf8"
)

type Category struct {
	ID          string
	Name        string
	Description *string
}

type Product struct {
	ID                 string
	BusinessID         string
	CategoryID         string
	Name               string
	Description        *string
	PriceHTCents       int64
	VATRateBasisPoints int
	Stock              int
	IsActive           bool
}

// Validate checks product values without depending on persistence.
// Category existence must be checked by the application using its repository.
func (p Product) Validate() error {
	name := strings.TrimSpace(p.Name)
	if !utf8.ValidString(name) || name == "" || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) > 200 {
		return fmt.Errorf("product name must contain 1 to 200 characters: %w", ErrInvalidProduct)
	}
	if p.Description != nil && (!utf8.ValidString(*p.Description) || strings.ContainsRune(*p.Description, 0)) {
		return fmt.Errorf("invalid product description: %w", ErrInvalidProduct)
	}
	if strings.TrimSpace(p.CategoryID) == "" {
		return fmt.Errorf("category is required: %w", ErrInvalidProduct)
	}
	if p.Stock < 0 || int64(p.Stock) > math.MaxInt32 {
		return fmt.Errorf("stock must fit a non-negative SQL integer: %w", ErrInvalidProduct)
	}
	if _, err := p.PriceTTC(); err != nil {
		return fmt.Errorf("product price: %w", err)
	}
	return nil
}

// PriceTTC returns the unit price including VAT in cents.
// VAT uses basis points (2000 = 20%); half cents round upwards.
func (p Product) PriceTTC() (int64, error) {
	if p.PriceHTCents < 0 || p.VATRateBasisPoints < 0 || int64(p.VATRateBasisPoints) > math.MaxInt32 {
		return 0, fmt.Errorf("price and VAT must be non-negative and VAT must fit a SQL integer: %w", ErrInvalidProduct)
	}

	// An intermediate product can exceed int64 even when the final TTC fits.
	// Use exact integers until the final result has been checked.
	price := big.NewInt(p.PriceHTCents)
	tax := new(big.Int).Mul(price, big.NewInt(int64(p.VATRateBasisPoints)))
	tax.Add(tax, big.NewInt(5000))
	tax.Quo(tax, big.NewInt(10000))
	total := new(big.Int).Add(price, tax)
	if !total.IsInt64() {
		return 0, ErrPriceOverflow
	}
	return total.Int64(), nil
}
