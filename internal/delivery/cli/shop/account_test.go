package shop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
)

func TestFailedAccountSwitchClearsPreviousSession(t *testing.T) {
	var revoked atomic.Bool
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/auth/logout" || r.Header.Get("Authorization") != "Bearer old-token" {
			t.Error("wrong logout request")
		}
		revoked.Store(true)
		w.WriteHeader(204)
	}))
	defer backend.Close()
	c, _ := api.New(backend.URL, "old-token")
	m := New(context.Background(), c, false)
	code := "BSK-ABC123"
	m.cart = dto.Cart{BusinessID: &code, Items: []dto.CartLine{{Name: "Private product"}}}
	m.detail = dto.Product{Name: "Private product"}
	m.email = "old@example.com"
	m.page = "panier"
	_, cmd := m.Update(key('l'))
	if m.api.Token != "" || len(m.cart.Items) != 0 || m.email != "" || m.detail.Name != "" {
		t.Fatal("old account state retained")
	}
	batch := cmd().(tea.BatchMsg)
	m.Update(batch[1]())
	if !revoked.Load() || m.form == nil {
		t.Fatal("session not revoked before login")
	}
	m.Update(result{kind: "login", err: &api.Error{Status: 401, Message: "invalid credentials"}})
	if m.api.Token != "" || m.form == nil || strings.Contains(m.View().Content, "Private product") {
		t.Fatal("failed login restored old account")
	}
}

func TestRejectedAdminLoginRevokesIssuedToken(t *testing.T) {
	var revoked atomic.Bool
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer customer-token" {
			t.Error("wrong rejected token")
		}
		revoked.Store(true)
		w.WriteHeader(204)
	}))
	defer backend.Close()
	c, _ := api.New(backend.URL, "")
	m := New(context.Background(), c, true)
	value := &login{Token: "customer-token"}
	value.User.Role = "customer"
	_, cmd := m.Update(result{kind: "login", data: value})
	m.Update(cmd())
	if !revoked.Load() || m.api.Token != "" || m.form == nil {
		t.Fatal("rejected administrator session retained")
	}
}

func TestCartCodeIsVisible(t *testing.T) {
	c, _ := api.New("http://localhost:8080", "token")
	m := New(context.Background(), c, false)
	code := "BSK-ABC123"
	m.page = "panier"
	m.cart.BusinessID = &code
	if !strings.Contains(m.View().Content, code) {
		t.Fatal("cart code missing")
	}
}

func TestOwnAccountChangeClearsAdministratorData(t *testing.T) {
	c, _ := api.New("http://localhost:8080", "admin-session")
	m := New(context.Background(), c, true)
	m.userID, m.ownsToken = "admin-id", true
	m.users = []dto.User{{Email: "private@example.com"}}
	m.selectedUser = m.users[0]
	m.Update(result{kind: "userSaved", data: &dto.User{ID: "admin-id"}})
	if m.api.Token != "" || m.ownsToken || len(m.users) != 0 || m.selectedUser.Email != "" {
		t.Fatal("administrator state retained after own account update")
	}
}

func TestRevokedSessionReturnsToWelcome(t *testing.T) {
	c, _ := api.New("http://localhost:8080", "revoked-session")
	m := New(context.Background(), c, true)
	m.users = []dto.User{{Email: "private@example.com"}}
	m.Update(result{kind: "users", err: &api.Error{Status: 401, Message: "invalid credentials"}})
	if m.api.Token != "" || m.form == nil || len(m.users) != 0 || m.page != "accueil" {
		t.Fatal("revoked session still displayed")
	}
}
