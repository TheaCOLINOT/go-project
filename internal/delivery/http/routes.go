package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	applicationauth "github.com/TheaCOLINOT/go-project/internal/application/auth"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/middleware"
	domainuser "github.com/TheaCOLINOT/go-project/internal/domain/user"
)

type authUseCases interface {
	Register(ctx context.Context, email, password string) (domainuser.User, error)
	Login(ctx context.Context, email, password string) (domainuser.User, string, error)
	Authenticate(ctx context.Context, token string) (domainuser.User, error)
	Logout(ctx context.Context, token string) error
}

type userUseCases interface {
	GetByID(ctx context.Context, id string) (domainuser.User, error)
	List(ctx context.Context, role string) ([]domainuser.User, error)
}

type confirmationUseCases interface {
	Confirm(ctx context.Context, email, code string) (domainuser.User, error)
	ResendConfirmation(ctx context.Context, email string) (string, error)
}

type forgotPasswordUseCases interface {
	ForgotPassword(ctx context.Context, email string) (string, error)
}

type requestPasswordResetUseCases interface {
	RequestPasswordReset(ctx context.Context, email string) (string, error)
}

type resetPasswordUseCases interface {
	ResetPassword(ctx context.Context, email, code, newPassword string) (domainuser.User, error)
}

// NewRouter creates the HTTP routes for the application.
func NewRouter(authService authUseCases, userService userUseCases, modules ...Module) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})

	mux.HandleFunc("POST /api/auth/register", func(w http.ResponseWriter, r *http.Request) {
		var request credentialsRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		account, err := authService.Register(r.Context(), request.Email, request.Password)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, toUserResponse(account))
	})

	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		var request credentialsRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		account, token, err := authService.Login(r.Context(), request.Email, request.Password)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, loginResponse{
			User:        toUserResponse(account),
			AccessToken: token,
			TokenType:   "Bearer",
		})
	})

	mux.HandleFunc("POST /api/auth/confirm", func(w http.ResponseWriter, r *http.Request) {
		var request confirmationRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		confirmationService, ok := authService.(confirmationUseCases)
		if !ok {
			writeError(w, http.StatusNotImplemented, "confirmation is not available")
			return
		}
		account, err := confirmationService.Confirm(r.Context(), request.Email, request.Code)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toUserResponse(account))
	})

	mux.HandleFunc("POST /api/auth/resend-confirmation", func(w http.ResponseWriter, r *http.Request) {
		var request resendConfirmationRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		confirmationService, ok := authService.(confirmationUseCases)
		if !ok {
			writeError(w, http.StatusNotImplemented, "confirmation is not available")
			return
		}
		if _, err := confirmationService.ResendConfirmation(r.Context(), request.Email); err != nil {
			writeServiceError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/auth/forgot-password", func(w http.ResponseWriter, r *http.Request) {
		var request resendConfirmationRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		var resetErr error
		if resetService, ok := authService.(forgotPasswordUseCases); ok {
			_, resetErr = resetService.ForgotPassword(r.Context(), request.Email)
		} else if resetService, ok := authService.(requestPasswordResetUseCases); ok {
			_, resetErr = resetService.RequestPasswordReset(r.Context(), request.Email)
		} else {
			writeError(w, http.StatusNotImplemented, "password reset is not available")
			return
		}
		if resetErr != nil && !errors.Is(resetErr, applicationauth.ErrInvalidCredentials) {
			writeServiceError(w, resetErr)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("POST /api/auth/reset-password", func(w http.ResponseWriter, r *http.Request) {
		var request resetPasswordRequest
		if err := decodeJSON(w, r, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		resetService, ok := authService.(resetPasswordUseCases)
		if !ok {
			writeError(w, http.StatusNotImplemented, "password reset is not available")
			return
		}
		newPassword := request.NewPassword
		if newPassword == "" {
			newPassword = request.Password
		}
		account, err := resetService.ResetPassword(r.Context(), request.Email, request.Code, newPassword)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toUserResponse(account))
	})

	mux.Handle("GET /api/users/me", middleware.RequireAuth(authService, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		account, ok := middleware.UserFromContext(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		account, err := userService.GetByID(r.Context(), account.ID)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, toUserResponse(account))
	})))

	mux.Handle("POST /api/auth/logout", middleware.RequireAuth(authService, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, err := bearerToken(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		if err := authService.Logout(r.Context(), token); err != nil {
			writeServiceError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})))

	mux.Handle("GET /api/admin/users", middleware.RequireAdmin(authService, listUsers(userService)))

	for _, module := range modules {
		module.register(mux, authService)
	}
	return mux
}

type Module interface {
	register(*http.ServeMux, authUseCases)
}

type accountHandler func(http.ResponseWriter, *http.Request, domainuser.User)

func (handle accountHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	account, ok := middleware.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}
	handle(w, r, account)
}

func authenticated(auth authUseCases, handle accountHandler) http.Handler {
	return middleware.RequireAuth(auth, handle)
}

func adminOnly(auth authUseCases, handle accountHandler) http.Handler {
	return middleware.RequireAdmin(auth, handle)
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type confirmationRequest struct {
	Email string `json:"email"`
	Code  string `json:"code"`
}

type resendConfirmationRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Email       string `json:"email"`
	Code        string `json:"code"`
	Password    string `json:"password"`
	NewPassword string `json:"new_password"`
}

type loginResponse struct {
	User        dto.User `json:"user"`
	AccessToken string   `json:"access_token"`
	TokenType   string   `json:"token_type"`
}

func toUserResponse(account domainuser.User) dto.User {
	return dto.User{
		ID:          account.ID,
		BusinessID:  account.BusinessID,
		Email:       account.Email,
		Role:        account.Role,
		IsConfirmed: account.IsConfirmed,
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("request body must contain one JSON value")
	}
	return nil
}

func bearerToken(r *http.Request) (string, error) {
	header := r.Header.Get("Authorization")
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", fmt.Errorf("missing bearer token")
	}
	return token, nil
}

func writeServiceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domainuser.ErrProtectedAccount):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domainuser.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, applicationauth.ErrInvalidCredentials),
		errors.Is(err, applicationauth.ErrInvalidToken):
		writeError(w, http.StatusUnauthorized, "invalid credentials")
	case errors.Is(err, applicationauth.ErrAccountNotConfirmed):
		writeError(w, http.StatusForbidden, "account is not confirmed")
	case errors.Is(err, applicationauth.ErrInvalidConfirmationCode):
		writeError(w, http.StatusBadRequest, "invalid or expired confirmation code")
	case errors.Is(err, applicationauth.ErrInvalidResetCode):
		writeError(w, http.StatusBadRequest, "invalid or expired password reset code")
	case errors.Is(err, applicationauth.ErrAccountAlreadyConfirmed):
		writeError(w, http.StatusConflict, "account is already confirmed")
	case errors.Is(err, applicationauth.ErrInvalidEmail),
		errors.Is(err, applicationauth.ErrInvalidPassword),
		errors.Is(err, domainuser.ErrInvalidRole):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domainuser.ErrEmailAlreadyExists):
		writeError(w, http.StatusConflict, "email already exists")
	case errors.Is(err, domainuser.ErrNotFound):
		writeError(w, http.StatusNotFound, "user not found")
	default:
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, struct {
		Error string `json:"error"`
	}{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
