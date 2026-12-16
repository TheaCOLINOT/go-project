package integration

import (
	"context"
	"errors"
	"testing"

	"github.com/TheaCOLINOT/go-project/internal/application/auth"
	"github.com/TheaCOLINOT/go-project/internal/domain/user"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/security"
)

func TestFirstAdmin(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	users := postgres.NewUserRepository(db)
	accounts := auth.New(users, postgres.NewAuthTokenRepository(db), testHasher{})
	customer, err := accounts.Register(ctx, "lea@example.org", "client-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.InitAdmin(ctx, users, testHasher{}.Hash, "LEA@example.org", "autre-test"); !errors.Is(err, user.ErrEmailAlreadyExists) {
		t.Fatalf("duplicate email: %v", err)
	}
	saved, err := users.FindByID(ctx, customer.ID)
	if err != nil || saved.Role != user.RoleCustomer || saved.IsConfirmed || saved.PasswordHash != customer.PasswordHash {
		t.Fatal("compte client modifié")
	}
	if err := auth.InitAdmin(ctx, users, security.HashPassword, "  ADMIN@example.org ", "premier-test"); err != nil {
		t.Fatal(err)
	}
	if err := auth.InitAdmin(ctx, users, testHasher{}.Hash, "other@example.org", "second-test"); !errors.Is(err, user.ErrAdminExists) {
		t.Fatal(err)
	}
	admins, err := users.List(ctx, user.RoleAdmin)
	if err != nil || len(admins) != 1 || admins[0].Email != "admin@example.org" || !admins[0].IsConfirmed {
		t.Fatal("administrateur initial incorrect")
	}
	saved, err = users.FindByID(ctx, admins[0].ID)
	if err != nil || !security.VerifyPassword(saved.PasswordHash, "premier-test") {
		t.Fatal("mot de passe incorrect")
	}
}

func TestConcurrentAdminCreation(t *testing.T) {
	db := testDatabase(t)
	repo := postgres.NewUserRepository(db)
	results := make(chan error, 2)
	start := make(chan struct{})
	for _, email := range []string{"a@example.org", "b@example.org"} {
		go func() {
			<-start
			results <- auth.InitAdmin(context.Background(), repo, testHasher{}.Hash, email, "admin-test")
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	if first != nil || !errors.Is(second, user.ErrAdminExists) {
		t.Fatalf("initialisations simultanées: %v, %v", first, second)
	}
}
