package payment

import (
	"context"
	"time"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
	"github.com/TheaCOLINOT/go-project/internal/domain/payment"
)

type Repository interface {
	Preview(ctx context.Context, userID string) (payment.Preview, error)
	Checkout(ctx context.Context, userID, version string) (order.Order, error)
}

type Service struct{ payments Repository }

func New(repo Repository) *Service { return &Service{payments: repo} }

func (s *Service) Preview(ctx context.Context, userID string) (payment.Preview, error) {
	return s.payments.Preview(ctx, userID)
}

func (s *Service) Pay(ctx context.Context, userID, version string, card payment.Card) (order.Order, error) {
	if err := card.Validate(time.Now().UTC()); err != nil {
		return order.Order{}, err
	}
	if version == "" {
		return order.Order{}, payment.ErrCartChanged
	}
	return s.payments.Checkout(ctx, userID, version)
}
