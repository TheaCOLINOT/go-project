package auth

import (
	"context"

	"github.com/TheaCOLINOT/go-project/internal/domain/user"
)

type AdminCreator interface {
	CreateFirstAdmin(ctx context.Context, account user.User) error
}

func InitAdmin(ctx context.Context, users AdminCreator, hash func(string) (string, error), email, password string) error {
	account, err := newAccount(email, password, hash)
	if err != nil {
		return err
	}
	account.Role = user.RoleAdmin
	account.IsConfirmed = true
	return users.CreateFirstAdmin(ctx, account)
}
