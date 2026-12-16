package cart

import (
	"errors"
	"github.com/TheaCOLINOT/go-project/internal/domain/product"
	"math"
	"testing"
)

func TestCalculate(t *testing.T) {
	for _, tt := range []struct {
		name  string
		lines []Line
		want  int64
		err   error
	}{
		{name: "empty"},
		{name: "unit rounding before quantity", lines: []Line{{CartItem: CartItem{Quantity: 3}, Product: product.Product{PriceHTCents: 1, VATRateBasisPoints: 5000}}}, want: 6},
		{name: "multiple lines", lines: []Line{{CartItem: CartItem{Quantity: 2}, Product: product.Product{PriceHTCents: 5000, VATRateBasisPoints: 2000}}, {CartItem: CartItem{Quantity: 1}, Product: product.Product{PriceHTCents: 10000, VATRateBasisPoints: 550}}}, want: 22550},
		{name: "zero quantity", lines: []Line{{CartItem: CartItem{Quantity: 0}}}, err: ErrInvalid},
		{name: "line overflow", lines: []Line{{CartItem: CartItem{Quantity: 2}, Product: product.Product{PriceHTCents: math.MaxInt64}}}, err: ErrAmountOverflow},
		{name: "total overflow", lines: []Line{{CartItem: CartItem{Quantity: 1}, Product: product.Product{PriceHTCents: math.MaxInt64}}, {CartItem: CartItem{Quantity: 1}, Product: product.Product{PriceHTCents: 1}}}, err: ErrAmountOverflow},
	} {
		t.Run(tt.name, func(t *testing.T) {
			v := View{Items: tt.lines}
			err := v.Calculate()
			if !errors.Is(err, tt.err) || err == nil && v.TotalTTCCents != tt.want {
				t.Fatalf("Calculate()=(%d,%v), want (%d,%v)", v.TotalTTCCents, err, tt.want, tt.err)
			}
		})
	}
}
