package user

import (
	"context"
	"fmt"
	"net/mail"
	"strings"

	"github.com/TheaCOLINOT/go-project/internal/domain/identifier"
	domain "github.com/TheaCOLINOT/go-project/internal/domain/user"
)

// AccountChanges distinguishes missing PATCH fields from explicit values.
type AccountChanges struct {
	Email       *string
	Role        *string
	IsConfirmed *bool
}

type AdminRepository interface {
	Reader
	Create(context.Context, domain.User) (domain.User, error)
	UpdateAccount(context.Context, string, string, AccountChanges) (domain.User, error)
	DeleteAccount(context.Context, string, string) error
}

type AdminService struct {
	users AdminRepository
	hash  func(string) (string, error)
}

func NewAdmin(users AdminRepository, hash func(string) (string, error)) *AdminService {
	return &AdminService{users: users, hash: hash}
}

func validEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email || len(email) > 320 || !strings.Contains(email, "@") {
		return "", domain.ErrInvalidInput
	}
	return email, nil
}
func validRole(role string) bool { return role == domain.RoleAdmin || role == domain.RoleCustomer }

func (s *AdminService) Create(ctx context.Context, email, password, role string, confirmed bool) (domain.User, error) {
	email, err := validEmail(email)
	if err != nil {
		return domain.User{}, err
	}
	if role == "" {
		role = domain.RoleCustomer
	}
	if !validRole(role) || len(password) < 8 || len(password) > 256 {
		return domain.User{}, domain.ErrInvalidInput
	}
	hash, err := s.hash(password)
	if err != nil {
		return domain.User{}, err
	}
	code, err := identifier.NewBusiness("USR")
	if err != nil {
		return domain.User{}, err
	}
	return s.users.Create(ctx, domain.User{BusinessID: code, Email: email, PasswordHash: hash, Role: role, IsConfirmed: confirmed})
}

func (s *AdminService) Get(ctx context.Context, id string) (domain.User, error) {
	if !identifier.ValidUUID(id) {
		return domain.User{}, domain.ErrInvalidInput
	}
	return s.users.FindByID(ctx, id)
}

func (s *AdminService) Update(ctx context.Context, actor, id string, changes AccountChanges) (domain.User, error) {
	if !identifier.ValidUUID(actor) || !identifier.ValidUUID(id) {
		return domain.User{}, domain.ErrInvalidInput
	}
	if changes.Email == nil && changes.Role == nil && changes.IsConfirmed == nil {
		return domain.User{}, fmt.Errorf("empty update: %w", domain.ErrInvalidInput)
	}
	if changes.Email != nil {
		email, err := validEmail(*changes.Email)
		if err != nil {
			return domain.User{}, err
		}
		changes.Email = &email
	}
	if changes.Role != nil && !validRole(*changes.Role) {
		return domain.User{}, domain.ErrInvalidRole
	}
	return s.users.UpdateAccount(ctx, actor, id, changes)
}

func (s *AdminService) Delete(ctx context.Context, actor, id string) error {
	if !identifier.ValidUUID(actor) || !identifier.ValidUUID(id) {
		return domain.ErrInvalidInput
	}
	return s.users.DeleteAccount(ctx, actor, id)
}
