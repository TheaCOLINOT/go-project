package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	domainuser "github.com/TheaCOLINOT/go-project/internal/domain/user"
)

func TestRegisterLoginAuthenticateAndLogout(t *testing.T) {
	users := &memoryUsers{byEmail: make(map[string]domainuser.User)}
	tokens := &memoryTokens{byHash: make(map[string]domainuser.AuthToken)}
	service := New(users, tokens, testHasher{})
	now := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	service.newConfirmationCode = func() (string, string, error) {
		return "123456", hashToken("123456"), nil
	}

	account, err := service.Register(context.Background(), "  Ada@Example.com ", "correct-password")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if account.Email != "ada@example.com" || account.Role != "customer" || account.PasswordHash == "correct-password" {
		t.Fatalf("Register() account = %#v", account)
	}
	if _, _, err := service.Login(context.Background(), "ADA@example.com", "correct-password"); !errors.Is(err, ErrAccountNotConfirmed) {
		t.Fatalf("Login() before confirmation error = %v, want ErrAccountNotConfirmed", err)
	}
	if _, err := service.Confirm(context.Background(), "ada@example.com", "123456"); err != nil {
		t.Fatalf("Confirm() error = %v", err)
	}

	authenticated, rawToken, err := service.Login(context.Background(), "ADA@example.com", "correct-password")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if authenticated.ID != account.ID {
		t.Fatalf("Login() user ID = %q, want %q", authenticated.ID, account.ID)
	}
	tokenHash := hashToken(rawToken)
	if strings.Contains(tokens.byHash[tokenHash].TokenHash, rawToken) || tokenHash == rawToken {
		t.Fatal("stored token was not hashed")
	}

	resolved, err := service.Authenticate(context.Background(), rawToken)
	if err != nil || resolved.ID != account.ID {
		t.Fatalf("Authenticate() = (%#v, %v), want user %q", resolved, err, account.ID)
	}
	if err := service.Logout(context.Background(), rawToken); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if _, err := service.Authenticate(context.Background(), rawToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("Authenticate() after logout error = %v, want ErrInvalidToken", err)
	}
}

func TestRegisterAndLoginRejectInvalidInput(t *testing.T) {
	service := New(&memoryUsers{byEmail: make(map[string]domainuser.User)}, &memoryTokens{byHash: make(map[string]domainuser.AuthToken)}, testHasher{})

	if _, err := service.Register(context.Background(), "not-an-email", "correct-password"); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("Register() error = %v, want ErrInvalidEmail", err)
	}
	if _, err := service.Register(context.Background(), "ada@example.com", "short"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("Register() error = %v, want ErrInvalidPassword", err)
	}
	if _, _, err := service.Login(context.Background(), "ada@example.com", "wrong-password"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
	}
}

func TestForgotAndResetPassword(t *testing.T) {
	users := &memoryUsers{byEmail: make(map[string]domainuser.User)}
	tokens := &memoryTokens{byHash: make(map[string]domainuser.AuthToken)}
	service := New(users, tokens, testHasher{})
	now := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	service.newConfirmationCode = func() (string, string, error) {
		return "654321", hashToken("654321"), nil
	}

	account, err := service.Register(context.Background(), "ada@example.com", "old-password")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	account.IsConfirmed = true
	users.byEmail[account.Email] = account

	code, err := service.ForgotPassword(context.Background(), "ada@example.com")
	if err != nil || code != "654321" {
		t.Fatalf("ForgotPassword() = (%q, %v), want (654321, nil)", code, err)
	}
	resetAccount, err := service.ResetPassword(context.Background(), "ada@example.com", code, "new-password")
	if err != nil {
		t.Fatalf("ResetPassword() error = %v", err)
	}
	if resetAccount.PasswordHash != "test:new-password" {
		t.Fatalf("ResetPassword() password hash = %q", resetAccount.PasswordHash)
	}
	if _, err := service.ResetPassword(context.Background(), "ada@example.com", code, "another-password"); !errors.Is(err, ErrInvalidResetCode) {
		t.Fatalf("ResetPassword() reused code error = %v, want ErrInvalidResetCode", err)
	}
}

func TestConfirmationAndResetCodesExpire(t *testing.T) {
	users := &memoryUsers{byEmail: make(map[string]domainuser.User)}
	tokens := &memoryTokens{byHash: make(map[string]domainuser.AuthToken)}
	service := New(users, tokens, testHasher{})
	now := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }
	service.newConfirmationCode = func() (string, string, error) {
		return "123456", hashToken("123456"), nil
	}

	account, err := service.Register(context.Background(), "ada@example.com", "old-password")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	service.now = func() time.Time { return now.Add(confirmationLifetime) }
	if _, err := service.Confirm(context.Background(), account.Email, "123456"); !errors.Is(err, ErrInvalidConfirmationCode) {
		t.Fatalf("Confirm() at expiry error = %v, want ErrInvalidConfirmationCode", err)
	}

	account.IsConfirmed = true
	users.byEmail[account.Email] = account
	service.now = func() time.Time { return now }
	if _, err := service.ForgotPassword(context.Background(), account.Email); err != nil {
		t.Fatalf("ForgotPassword() error = %v", err)
	}
	service.now = func() time.Time { return now.Add(passwordResetLifetime) }
	if _, err := service.ResetPassword(context.Background(), account.Email, "123456", "new-password"); !errors.Is(err, ErrInvalidResetCode) {
		t.Fatalf("ResetPassword() at expiry error = %v, want ErrInvalidResetCode", err)
	}
}

func TestRegisterAndResendSendConfirmationCode(t *testing.T) {
	users := &memoryUsers{byEmail: make(map[string]domainuser.User)}
	tokens := &memoryTokens{byHash: make(map[string]domainuser.AuthToken)}
	sender := &memoryConfirmationSender{}
	service := New(users, tokens, testHasher{}, sender)
	service.newConfirmationCode = func() (string, string, error) {
		return "654321", hashToken("654321"), nil
	}

	account, err := service.Register(context.Background(), "ada@example.com", "correct-password")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if sender.email != account.Email || sender.code != "654321" {
		t.Fatalf("Register() sender = (%q, %q), want (%q, %q)", sender.email, sender.code, account.Email, "654321")
	}

	sender.email, sender.code = "", ""
	code, err := service.ResendConfirmation(context.Background(), account.Email)
	if err != nil {
		t.Fatalf("ResendConfirmation() error = %v", err)
	}
	if code != "654321" || sender.email != account.Email || sender.code != "654321" {
		t.Fatalf("ResendConfirmation() = (%q, %q, %q)", code, sender.email, sender.code)
	}
}

func TestConfirmationCodeIsSixDigitsAndUniformFormat(t *testing.T) {
	for range 100 {
		code, hash, err := newConfirmationCode()
		if err != nil {
			t.Fatalf("newConfirmationCode() error = %v", err)
		}
		if len(code) != 6 {
			t.Fatalf("newConfirmationCode() code length = %d, want 6", len(code))
		}
		for _, digit := range code {
			if digit < '0' || digit > '9' {
				t.Fatalf("newConfirmationCode() code = %q, want digits only", code)
			}
		}
		if hash != hashToken(code) {
			t.Fatalf("newConfirmationCode() hash = %q, want hash of %q", hash, code)
		}
	}
}

type testHasher struct{}

func (testHasher) Hash(password string) (string, error) { return "test:" + password, nil }
func (testHasher) Verify(encoded, password string) bool { return encoded == "test:"+password }

type memoryConfirmationSender struct {
	email string
	code  string
}

func (s *memoryConfirmationSender) Send(_ context.Context, email, code string) error {
	s.email = email
	s.code = code
	return nil
}

type memoryUsers struct {
	byEmail map[string]domainuser.User
	nextID  int
}

func (r *memoryUsers) Create(_ context.Context, account domainuser.User) (domainuser.User, error) {
	if _, exists := r.byEmail[account.Email]; exists {
		return domainuser.User{}, domainuser.ErrEmailAlreadyExists
	}
	r.nextID++
	account.ID = string(rune('0' + r.nextID))
	r.byEmail[account.Email] = account
	return account, nil
}

func (r *memoryUsers) FindByID(_ context.Context, id string) (domainuser.User, error) {
	for _, account := range r.byEmail {
		if account.ID == id {
			return account, nil
		}
	}
	return domainuser.User{}, domainuser.ErrNotFound
}

func (r *memoryUsers) FindByEmail(_ context.Context, email string) (domainuser.User, error) {
	account, exists := r.byEmail[email]
	if !exists {
		return domainuser.User{}, domainuser.ErrNotFound
	}
	return account, nil
}

func (r *memoryUsers) Confirm(_ context.Context, id string) (domainuser.User, error) {
	for email, account := range r.byEmail {
		if account.ID == id {
			account.IsConfirmed = true
			r.byEmail[email] = account
			return account, nil
		}
	}
	return domainuser.User{}, domainuser.ErrNotFound
}

func (r *memoryUsers) UpdatePassword(_ context.Context, id, passwordHash string) (domainuser.User, error) {
	for email, account := range r.byEmail {
		if account.ID == id {
			account.PasswordHash = passwordHash
			r.byEmail[email] = account
			return account, nil
		}
	}
	return domainuser.User{}, domainuser.ErrNotFound
}

type memoryTokens struct {
	byHash map[string]domainuser.AuthToken
}

func (r *memoryTokens) Create(_ context.Context, token domainuser.AuthToken) error {
	r.byHash[token.TokenHash] = token
	return nil
}

func (r *memoryTokens) Find(_ context.Context, tokenHash, purpose string) (domainuser.AuthToken, error) {
	token, exists := r.byHash[tokenHash]
	if !exists || token.Purpose != purpose {
		return domainuser.AuthToken{}, domainuser.ErrNotFound
	}
	return token, nil
}

func (r *memoryTokens) Revoke(_ context.Context, tokenHash string, usedAt time.Time) error {
	token, exists := r.byHash[tokenHash]
	if !exists || token.UsedAt != nil {
		return domainuser.ErrNotFound
	}
	token.UsedAt = &usedAt
	r.byHash[tokenHash] = token
	return nil
}

func (r *memoryTokens) RevokeActive(_ context.Context, userID, purpose string, usedAt time.Time) error {
	for hash, token := range r.byHash {
		if token.UserID == userID && token.Purpose == purpose && token.UsedAt == nil {
			token.UsedAt = &usedAt
			r.byHash[hash] = token
		}
	}
	return nil
}
