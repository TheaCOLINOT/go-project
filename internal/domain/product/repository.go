package product

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/TheaCOLINOT/go-project/internal/domain/identifier"
)

// Filter combines catalogue criteria; all price bounds are inclusive cents.
type Filter struct {
	Name, Description, CategoryID string
	MinHT, MaxHT, MinTTC, MaxTTC  *int64
}

// Validate rejects invalid IDs and price ranges before persistence is called.
func (f Filter) Validate() error {
	for _, text := range []string{f.Name, f.Description} {
		if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
			return fmt.Errorf("invalid search text: %w", ErrInvalidProduct)
		}
	}
	if f.CategoryID != "" && !identifier.ValidUUID(f.CategoryID) {
		return fmt.Errorf("invalid category ID: %w", ErrInvalidProduct)
	}
	for _, bounds := range [][2]*int64{{f.MinHT, f.MaxHT}, {f.MinTTC, f.MaxTTC}} {
		if bounds[0] != nil && *bounds[0] < 0 || bounds[1] != nil && *bounds[1] < 0 || bounds[0] != nil && bounds[1] != nil && *bounds[0] > *bounds[1] {
			return fmt.Errorf("invalid price range: %w", ErrInvalidProduct)
		}
	}
	return nil
}

// Repository is the persistence required by product use cases.
type Repository interface {
	Create(context.Context, Product) (Product, error)
	FindByID(context.Context, string) (Product, error)
	List(context.Context, Filter) ([]Product, error)
	Categories(context.Context) ([]Category, error)
}
