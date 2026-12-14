package order

import (
	"errors"
	"math"
)

var (
	ErrCustomer  = errors.New("client introuvable")
	ErrSelection = errors.New("sélectionnez chaque produit une seule fois avec une quantité positive")
)

type Selection struct {
	Code     string
	Quantity int
}

type ProductChoice struct {
	Code     string
	Name     string
	PriceTTC int64
	Stock    int
}

type Options struct {
	Customers []string
	Products  []ProductChoice
}

func ValidateSelection(items []Selection) error {
	if len(items) == 0 {
		return ErrEmpty
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item.Code == "" || seen[item.Code] || item.Quantity < 1 || item.Quantity > math.MaxInt32 {
			return ErrSelection
		}
		seen[item.Code] = true
	}
	return nil
}
