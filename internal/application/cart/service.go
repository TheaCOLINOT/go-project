package cart

import (
	"context"

	domain "github.com/TheaCOLINOT/go-project/internal/domain/cart"
	"github.com/TheaCOLINOT/go-project/internal/domain/identifier"
)

// Repository implements atomic, owner-scoped cart operations.
type Repository interface {
	Get(context.Context, string) (domain.View, error)
	Add(context.Context, string, string, int) (domain.View, error)
	Set(context.Context, string, string, int) (domain.View, error)
	Delete(context.Context, string, string) error
}

// Service implements authenticated cart use cases.
type Service struct{ carts Repository }

// New injects cart persistence.
func New(carts Repository) *Service { return &Service{carts: carts} }

// Get returns only the authenticated owner's cart.
func (s *Service) Get(ctx context.Context, user string) (domain.View, error) {
	if !identifier.ValidUUID(user) {
		return domain.View{}, domain.ErrInvalid
	}
	return s.carts.Get(ctx, user)
}

// Add adds to an existing quantity, with server-side stock and price checks.
func (s *Service) Add(ctx context.Context, user, product string, quantity int) (domain.View, error) {
	if !identifier.ValidUUID(user) || !identifier.ValidUUID(product) || !domain.ValidQuantity(quantity) {
		return domain.View{}, domain.ErrInvalid
	}
	return s.carts.Add(ctx, user, product, quantity)
}

// Set replaces the quantity of an owner-scoped cart item.
func (s *Service) Set(ctx context.Context, user, item string, quantity int) (domain.View, error) {
	if !identifier.ValidUUID(user) || !identifier.ValidUUID(item) || !domain.ValidQuantity(quantity) {
		return domain.View{}, domain.ErrInvalid
	}
	return s.carts.Set(ctx, user, item, quantity)
}

// Delete removes a line owned by the authenticated user.
func (s *Service) Delete(ctx context.Context, user, item string) error {
	if !identifier.ValidUUID(user) || !identifier.ValidUUID(item) {
		return domain.ErrInvalid
	}
	return s.carts.Delete(ctx, user, item)
}
