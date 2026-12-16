package order

import (
	"context"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
)

type Reader interface {
	List(ctx context.Context, customerID string) ([]order.Order, error)
	Get(ctx context.Context, customerID, code string) (order.Details, error)
}

type Service struct {
	orders Reader
}

func New(orders Reader) *Service {
	return &Service{orders: orders}
}

func (s *Service) List(ctx context.Context, customerID string) ([]order.Order, error) {
	if customerID == "" {
		return nil, order.ErrNotFound
	}
	return s.orders.List(ctx, customerID)
}

func (s *Service) Get(ctx context.Context, customerID, code string) (order.Details, error) {
	if customerID == "" || code == "" {
		return order.Details{}, order.ErrNotFound
	}
	return s.orders.Get(ctx, customerID, code)
}
