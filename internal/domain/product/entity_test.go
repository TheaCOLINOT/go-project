package product

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestPriceTTC(t *testing.T) {
	tests := []struct {
		name  string
		price int64
		vat   int
		want  int64
		err   error
	}{
		{name: "standard VAT", price: 5000, vat: 2000, want: 6000},
		{name: "fractional VAT", price: 10000, vat: 550, want: 10550},
		{name: "below half cent", price: 1, vat: 4999, want: 1},
		{name: "half cent", price: 1, vat: 5000, want: 2},
		{name: "above half cent", price: 1, vat: 5001, want: 2},
		{name: "free", price: 0, vat: 2000, want: 0},
		{name: "zero VAT", price: math.MaxInt64, vat: 0, want: math.MaxInt64},
		{name: "large intermediate", price: 1_000_000_000_000_000_000, vat: 2000, want: 1_200_000_000_000_000_000},
		{name: "negative price", price: -1, vat: 2000, err: ErrInvalidProduct},
		{name: "negative VAT", price: 100, vat: -1, err: ErrInvalidProduct},
		{name: "overflow", price: math.MaxInt64, vat: 1, err: ErrPriceOverflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Product{PriceHTCents: tt.price, VATRateBasisPoints: tt.vat}
			got, err := p.PriceTTC()
			if !errors.Is(err, tt.err) || got != tt.want {
				t.Fatalf("PriceTTC() = (%d, %v), want (%d, %v)", got, err, tt.want, tt.err)
			}
		})
	}
}

func TestProductValidate(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Product)
		err    error
	}{
		{name: "valid", change: func(p *Product) {}},
		{name: "empty name", change: func(p *Product) { p.Name = " \t\n" }, err: ErrInvalidProduct},
		{name: "NUL name", change: func(p *Product) { p.Name = "A\x00B" }, err: ErrInvalidProduct},
		{name: "NUL description", change: func(p *Product) { value := "A\x00B"; p.Description = &value }, err: ErrInvalidProduct},
		{name: "long name", change: func(p *Product) { p.Name = strings.Repeat("é", 201) }, err: ErrInvalidProduct},
		{name: "Unicode name limit", change: func(p *Product) { p.Name = strings.Repeat("é", 200) }},
		{name: "invalid UTF-8", change: func(p *Product) { p.Name = string([]byte{0xff}) }, err: ErrInvalidProduct},
		{name: "missing category", change: func(p *Product) { p.CategoryID = " " }, err: ErrInvalidProduct},
		{name: "negative stock", change: func(p *Product) { p.Stock = -1 }, err: ErrInvalidProduct},
		{name: "SQL stock limit", change: func(p *Product) { p.Stock = math.MaxInt32 }},
		{name: "negative price", change: func(p *Product) { p.PriceHTCents = -1 }, err: ErrInvalidProduct},
		{name: "negative VAT", change: func(p *Product) { p.VATRateBasisPoints = -1 }, err: ErrInvalidProduct},
		{name: "zero values", change: func(p *Product) { p.PriceHTCents = 0; p.VATRateBasisPoints = 0; p.Stock = 0 }},
		{name: "TTC overflow", change: func(p *Product) { p.PriceHTCents = math.MaxInt64 }, err: ErrPriceOverflow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := Product{Name: "Clavier", CategoryID: "550e8400-e29b-41d4-a716-446655440000", PriceHTCents: 5000, VATRateBasisPoints: 2000, Stock: 12}
			tt.change(&p)
			if err := p.Validate(); !errors.Is(err, tt.err) {
				t.Fatalf("Validate() error = %v, want %v", err, tt.err)
			}
		})
	}
}
