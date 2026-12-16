package payment

import (
	"testing"
	"time"
)

func TestValidateCard(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 59, 0, 0, time.UTC)
	const number = "4242 4242 4242 4242"
	if err := (Card{number, "12/26", "123"}).Validate(now); err != nil {
		t.Fatal(err)
	}
	for _, c := range []Card{
		{number, "11/26", "123"}, {number, "13/27", "123"}, {number, "12/30", "12a"},
		{"4242424242424241", "12/30", "123"}, {"0000000000000000", "12/30", "123"},
	} {
		if c.Validate(now) != ErrCard {
			t.Error("invalid card accepted")
		}
	}
}
