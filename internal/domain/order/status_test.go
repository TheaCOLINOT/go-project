package order

import (
	"slices"
	"testing"
)

func TestNext(t *testing.T) {
	cases := map[string][]string{
		Pending: {Paid, Cancelled}, Paid: {Shipping, Cancelled}, Shipping: {Delivered, Cancelled},
		Delivered: nil, Cancelled: nil, "unknown": nil,
	}
	for from, want := range cases {
		if !slices.Equal(Next(from), want) {
			t.Errorf("%s: %v", from, Next(from))
		}
	}
}

func TestCancellationReason(t *testing.T) {
	if _, err := CancellationReason(Cancelled, "  "); err != ErrReason {
		t.Fatal(err)
	}
	if _, err := CancellationReason(Paid, "texte"); err != ErrReason {
		t.Fatal(err)
	}
	got, err := CancellationReason(Cancelled, "  Demande du client  ")
	if err != nil || got == nil || *got != "Demande du client" {
		t.Fatal(got, err)
	}
}
