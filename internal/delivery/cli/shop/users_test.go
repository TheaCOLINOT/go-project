package shop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/charmbracelet/x/ansi"
)

func TestDeleteConfirmationButtonsRemainVisibleAfterResize(t *testing.T) {
	c, _ := api.New("http://localhost:8080", "administrator")
	m := New(context.Background(), c, true)
	m.selectedUser = dto.User{Email: "a.long.email.address.for.testing@example.com"}
	m.deleteUserForm()
	for _, width := range []int{80, 40, 100} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 24})
		visible := false
		for _, line := range strings.Split(ansi.Strip(m.form.View()), "\n") {
			if strings.Contains(line, "Yes") && strings.Contains(line, "No") && !strings.Contains(line, "enter") {
				visible = true
			}
		}
		if !visible {
			t.Fatalf("confirmation choices hidden at width %d: %s", width, m.form.View())
		}
	}
}

func TestAdministratorUserJourney(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	var user *dto.User
	actions := make(chan string, 10)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer administrator" {
			t.Error("admin session missing")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/products":
			io.WriteString(w, `{"items":[]}`)
		case "GET /api/admin/users":
			list := []dto.User{}
			if user != nil {
				list = append(list, *user)
			}
			json.NewEncoder(w).Encode(list)
		case "POST /api/admin/users":
			var input struct {
				Email, Password, Role string
				Confirmed             bool `json:"is_confirmed"`
			}
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Error(err)
			}
			if input.Email != "new@example.com" || input.Password != "initial-password" || input.Role != "customer" || input.Confirmed {
				t.Error("wrong created user")
			}
			user = &dto.User{ID: id, BusinessID: "USR-ABC123", Email: input.Email, Role: input.Role}
			actions <- "created"
			w.WriteHeader(201)
			json.NewEncoder(w).Encode(user)
		case "GET /api/admin/users/" + id:
			json.NewEncoder(w).Encode(user)
		case "PATCH /api/admin/users/" + id:
			if err := json.NewDecoder(r.Body).Decode(user); err != nil {
				t.Error(err)
			}
			if user.Email != "updated@example.com" || user.Role != "admin" || user.IsConfirmed {
				t.Error("wrong edited user")
			}
			actions <- "edited"
			json.NewEncoder(w).Encode(user)
		case "POST /api/admin/users/" + id + "/confirm":
			user.IsConfirmed = true
			actions <- "confirmed"
			json.NewEncoder(w).Encode(user)
		case "DELETE /api/admin/users/" + id:
			user = nil
			actions <- "deleted"
			w.WriteHeader(204)
		default:
			t.Error("unexpected request", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer backend.Close()
	c, _ := api.New(backend.URL, "administrator")
	u := startUI(t, New(context.Background(), c, true))
	u.wait("Aucun article")
	u.p.Send(key('u'))
	u.wait("Créer un utilisateur")
	u.choose(0)
	u.wait("Mot de passe initial")
	u.input("new@example.com")
	u.input("initial-password")
	u.press(tea.KeyEnter)
	u.press(tea.KeyEnter)
	u.wait("new@example.com")
	u.choose(2)
	u.wait("USR-ABC123")
	u.choose(0)
	u.wait("Compte confirmé")
	u.input("updated@example.com")
	u.choose(1)
	u.press(tea.KeyEnter)
	u.wait("updated@example.com")
	u.choose(2)
	u.wait("USR-ABC123")
	u.choose(1)
	u.wait("Créer un utilisateur")
	u.choose(2)
	u.wait("confirmé : true")
	u.choose(2)
	u.wait("Ses commandes seront conservées")
	u.press(tea.KeyLeft)
	u.press(tea.KeyEnter)
	u.wait("Créer un utilisateur")
	for _, expected := range []string{"created", "edited", "confirmed", "deleted"} {
		select {
		case actual := <-actions:
			if actual != expected {
				t.Fatalf("action %s, want %s", actual, expected)
			}
		default:
			t.Fatal("missing action", expected)
		}
	}
}
