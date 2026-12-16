package product

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/TheaCOLINOT/go-project/internal/domain/identifier"
	domain "github.com/TheaCOLINOT/go-project/internal/domain/product"
)

// Service implements product creation and public catalogue queries.
type Service struct{ products domain.Repository }

// New creates product use cases with explicit persistence.
func New(products domain.Repository) *Service { return &Service{products: products} }

// Create validates a product and assigns its server-owned fields.
func (s *Service) Create(ctx context.Context, p domain.Product) (domain.Product, error) {
	p.ID = ""
	p.Name = strings.TrimSpace(p.Name)
	p.IsActive = true
	if !identifier.ValidUUID(p.CategoryID) {
		return domain.Product{}, fmt.Errorf("invalid category ID: %w", domain.ErrInvalidProduct)
	}
	if err := p.Validate(); err != nil {
		return domain.Product{}, err
	}
	for attempt := 0; attempt < 3; attempt++ {
		var err error
		p.BusinessID, err = identifier.NewBusiness("PDT")
		if err != nil {
			return domain.Product{}, fmt.Errorf("generate product ID: %w", err)
		}
		created, err := s.products.Create(ctx, p)
		if !errors.Is(err, domain.ErrDuplicateBusinessID) {
			return created, err
		}
	}
	return domain.Product{}, fmt.Errorf("product ID retries exhausted: %w", domain.ErrDuplicateBusinessID)
}

// FindByID hides inactive products from the public catalogue.
func (s *Service) FindByID(ctx context.Context, id string) (domain.Product, error) {
	if !identifier.ValidUUID(id) {
		return domain.Product{}, domain.ErrInvalidProduct
	}
	p, err := s.products.FindByID(ctx, id)
	if err != nil {
		return p, err
	}
	if !p.IsActive {
		return domain.Product{}, domain.ErrNotFound
	}
	return p, nil
}

// List searches the catalogue with validated criteria.
func (s *Service) List(ctx context.Context, f domain.Filter) ([]domain.Product, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return s.products.List(ctx, f)
}

// Categories lists the available reference categories.
func (s *Service) Categories(ctx context.Context) ([]domain.Category, error) {
	return s.products.Categories(ctx)
}
