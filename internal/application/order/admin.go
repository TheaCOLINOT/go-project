package order

import (
	"context"
	"strings"

	"github.com/TheaCOLINOT/go-project/internal/domain/order"
)

type AdminRepository interface {
	ChangeStatus(ctx context.Context, actor, code, status string, reason *string) error
	ListAll(context.Context) ([]order.Order, error)
	GetAny(ctx context.Context, code string) (order.Details, error)
	AvailableProducts(context.Context) ([]order.ProductChoice, error)
	Create(ctx context.Context, actor, email string, items []order.Selection) (order.Order, error)
}

type AdminService struct{ orders AdminRepository }

func (s *AdminService) ChangeStatus(ctx context.Context, actor, code, status, reason string) error {
	detail, err := order.CancellationReason(status, reason)
	if err != nil {
		return err
	}
	return s.orders.ChangeStatus(ctx, actor, code, status, detail)
}

func NewAdmin(repo AdminRepository) *AdminService { return &AdminService{orders: repo} }

func (s *AdminService) List(ctx context.Context) ([]order.Order, error) { return s.orders.ListAll(ctx) }

func (s *AdminService) Get(ctx context.Context, code string) (order.Details, error) {
	return s.orders.GetAny(ctx, code)
}

func (s *AdminService) AvailableProducts(ctx context.Context) ([]order.ProductChoice, error) {
	return s.orders.AvailableProducts(ctx)
}

func (s *AdminService) Create(ctx context.Context, actor, email string, items []order.Selection) (order.Order, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return order.Order{}, order.ErrCustomer
	}
	if err := order.ValidateSelection(items); err != nil {
		return order.Order{}, err
	}
	return s.orders.Create(ctx, actor, email, items)
}
