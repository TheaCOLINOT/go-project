package user

import (
	"context"
	"fmt"

	domainuser "github.com/TheaCOLINOT/go-project/internal/domain/user"
)

type Reader interface {
	FindByID(ctx context.Context, id string) (domainuser.User, error)
	List(ctx context.Context, role string) ([]domainuser.User, error)
}

// Service implements user-facing use cases.
type Service struct {
	users Reader
}

// New creates a user service.
func New(users Reader) *Service {
	return &Service{users: users}
}

func (s *Service) List(ctx context.Context, role string) ([]domainuser.User, error) {
	if role != "" && role != domainuser.RoleCustomer && role != domainuser.RoleAdmin {
		return nil, domainuser.ErrInvalidRole
	}
	accounts, err := s.users.List(ctx, role)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return accounts, nil
}

// GetByID returns a user without exposing persistence details.
func (s *Service) GetByID(ctx context.Context, id string) (domainuser.User, error) {
	result, err := s.users.FindByID(ctx, id)
	if err != nil {
		return domainuser.User{}, fmt.Errorf("get user: %w", err)
	}
	return result, nil
}
