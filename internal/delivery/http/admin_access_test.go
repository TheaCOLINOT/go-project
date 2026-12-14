package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/TheaCOLINOT/go-project/internal/domain/user"
)

func TestAdminOrderAccess(t *testing.T) {
	routes := []struct{ method, path string }{
		{"GET", "/api/admin/orders"},
		{"GET", "/api/admin/orders/options"},
		{"GET", "/api/admin/orders/CMD-ABC123"},
		{"POST", "/api/admin/orders"},
		{"PATCH", "/api/admin/orders/CMD-ABC123/status"},
	}
	for _, tc := range []struct {
		name, role, token string
		want              int
	}{
		{"anonymous", "", "", http.StatusUnauthorized},
		{"invalid token", user.RoleAdmin, "expired", http.StatusUnauthorized},
		{"customer", user.RoleCustomer, "valid-token", http.StatusForbidden},
		{"unknown role", "other", "valid-token", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth := &routeAuthStub{account: user.User{ID: "actor", Role: tc.role}}
			router := NewRouter(auth, nil, AdminOrderRoutes(nil, nil))
			for _, route := range routes {
				r := httptest.NewRequest(route.method, route.path, nil)
				if tc.token != "" {
					r.Header.Set("Authorization", "Bearer "+tc.token)
				}
				w := httptest.NewRecorder()
				router.ServeHTTP(w, r)
				if w.Code != tc.want {
					t.Errorf("%s %s: got %d, want %d", route.method, route.path, w.Code, tc.want)
				}
			}
		})
	}
}
