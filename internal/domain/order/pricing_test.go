package order

import (
	"math"
	"regexp"
	"testing"
)

func TestPriceTTC(t *testing.T) {
	for _, tc := range []struct {
		ht   int64
		vat  int
		want int64
	}{
		{1000, 2000, 1200}, {100, 550, 106}, {1999, 550, 2109}, {5, 1000, 6}, {0, 0, 0},
		{1_000_000_000_000_000_000, 2000, 1_200_000_000_000_000_000},
	} {
		got, err := PriceTTC(tc.ht, tc.vat)
		if err != nil || got != tc.want {
			t.Errorf("%+v: %d %v", tc, got, err)
		}
	}
	if _, err := PriceTTC(math.MaxInt64, 2000); err == nil {
		t.Error("overflow")
	}
}

func TestTotal(t *testing.T) {
	items := []OrderItem{{Quantity: 2, UnitPriceTTCCents: 106}, {Quantity: 1, UnitPriceTTCCents: 500}}
	if total, err := Total(items); total != 712 || err != nil {
		t.Fatalf("%d: %v", total, err)
	}
	items[1].UnitPriceTTCCents = math.MaxInt64
	if _, err := Total(items); err != ErrInvalidAmount {
		t.Error("overflow")
	}
	if _, err := Total(nil); err != ErrEmpty {
		t.Error("empty order")
	}
}

func TestOrderCode(t *testing.T) {
	code, err := NewCode()
	if err != nil || !regexp.MustCompile("^CMD-[A-Z0-9]{6}$").MatchString(code) {
		t.Fatal(code, err)
	}
}
