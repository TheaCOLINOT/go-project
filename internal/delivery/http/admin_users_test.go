package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/domain/user"
)

func TestListUsers(t *testing.T) {
	directory := routeUserStub{account: user.User{
		ID: "1", BusinessID: "USR-ABC123", Role: user.RoleCustomer, Email: "lea@example.org",
		IsConfirmed: true, PasswordHash: "private-value",
	}}
	for _, tc := range []struct {
		name, role, token, query string
		status                   int
	}{
		{"anonymous", "", "", "", 401},
		{"customer", user.RoleCustomer, "valid-token", "", 403},
		{"admin", user.RoleAdmin, "valid-token", "", 200},
		{"empty", user.RoleAdmin, "valid-token", "?role=admin", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth := &routeAuthStub{account: user.User{ID: "actor", Role: tc.role}}
			r := httptest.NewRequest(http.MethodGet, "/api/admin/users"+tc.query, nil)
			if tc.token != "" {
				r.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			NewRouter(auth, directory).ServeHTTP(w, r)
			body := w.Body.String()
			if w.Code != tc.status || strings.Contains(body, "private-value") || strings.Contains(body, "password") {
				t.Fatalf("unexpected response: HTTP %d", w.Code)
			}
			if tc.status != 200 {
				return
			}
			if tc.name == "empty" {
				if strings.TrimSpace(body) != "[]" {
					t.Fatal(body)
				}
				return
			}
			var accounts []dto.User
			if err := json.Unmarshal(w.Body.Bytes(), &accounts); err != nil || len(accounts) != 1 || accounts[0] != toUserResponse(directory.account) {
				t.Fatalf("users: %v, error: %v", accounts, err)
			}
		})
	}
}
