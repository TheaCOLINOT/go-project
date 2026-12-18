package shop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/charmbracelet/x/ansi"
)

type uiTest struct {
	t *testing.T
	p *tea.Program
}

func startUI(t *testing.T, model *Model) uiTest {
	t.Helper()
	p := tea.NewProgram(observedShop{model}, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler(), tea.WithWindowSize(100, 40))
	done := make(chan error, 1)
	go func() { _, err := p.Run(); done <- err }()
	t.Cleanup(func() {
		p.Quit()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("interface did not exit")
		}
	})
	p.Send(tea.WindowSizeMsg{Width: 100, Height: 40})
	return uiTest{t, p}
}
func (u uiTest) wait(text string) {
	u.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last string
	for time.Now().Before(deadline) {
		reply := make(screenQuery, 1)
		u.p.Send(reply)
		select {
		case last = <-reply:
		case <-time.After(time.Second):
			u.t.Fatal("interface did not respond")
		}
		if strings.Contains(strings.Join(strings.Fields(ansi.Strip(last)), " "), text) {
			time.Sleep(30 * time.Millisecond)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	u.t.Fatalf("missing %q: %s", text, last)
}
func (u uiTest) press(code rune) {
	u.p.Send(tea.KeyPressMsg{Code: code})
	time.Sleep(30 * time.Millisecond)
}
func (u uiTest) input(text string) {
	u.p.Send(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
	u.p.Send(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
	u.p.Send(tea.PasteMsg{Content: text})
	u.press(tea.KeyEnter)
}
func (u uiTest) choose(index int) {
	for i := 0; i < index; i++ {
		u.press(tea.KeyDown)
	}
	u.press(tea.KeyEnter)
}

func TestPublicAccountJourney(t *testing.T) {
	calls := make(chan string, 20)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		var body map[string]string
		if r.Method == "POST" {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
		}
		if r.URL.Path != "/api/products" && body["email"] != "client@example.com" {
			t.Error("wrong email", body["email"])
		}
		switch r.URL.Path {
		case "/api/auth/register":
			if body["password"] != "initial-password" {
				t.Error("wrong registration password")
			}
			w.WriteHeader(201)
			io.WriteString(w, `{"email":"client@example.com"}`)
		case "/api/auth/confirm":
			if body["code"] != "123456" {
				t.Error("wrong confirmation code")
			}
			io.WriteString(w, `{}`)
		case "/api/auth/resend-confirmation", "/api/auth/forgot-password":
			w.WriteHeader(204)
		case "/api/auth/reset-password":
			if body["code"] != "654321" || body["new_password"] != "changed-password" {
				t.Error("wrong reset credentials")
			}
			io.WriteString(w, `{}`)
		case "/api/auth/login":
			if body["password"] != "changed-password" {
				t.Error("wrong login password")
			}
			io.WriteString(w, `{"access_token":"session","user":{"email":"client@example.com","role":"customer"}}`)
		case "/api/products":
			if r.Header.Get("Authorization") != "Bearer session" {
				t.Error("session missing")
			}
			io.WriteString(w, `{"items":[]}`)
		default:
			t.Error("unexpected request", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer backend.Close()
	c, _ := api.New(backend.URL, "")
	u := startUI(t, New(context.Background(), c, false))
	u.wait("Bienvenue")
	u.choose(1)
	u.wait("Confirmer le mot de passe")
	u.input("client@example.com")
	u.input("initial-password")
	u.input("initial-password")
	u.wait("Compte créé")
	u.press(tea.KeyEnter)
	u.input("123456")
	u.wait("Compte confirmé")
	u.press(tea.KeyEscape)
	u.wait("Bienvenue")
	u.choose(3)
	u.wait("Renvoyer le code · adresse e-mail")
	u.input("client@example.com")
	u.wait("Un nouveau code")
	u.press(tea.KeyEscape)
	u.wait("Bienvenue")
	u.choose(4)
	u.wait("Mot de passe oublié · adresse e-mail")
	u.input("client@example.com")
	u.wait("Code de réinitialisation reçu")
	u.press(tea.KeyEnter)
	u.input("654321")
	u.input("changed-password")
	u.input("changed-password")
	u.wait("Mot de passe modifié")
	u.input("client@example.com")
	u.input("changed-password")
	u.wait("Aucun article")
	for _, expected := range []string{"/api/auth/register", "/api/auth/confirm", "/api/auth/resend-confirmation", "/api/auth/forgot-password", "/api/auth/reset-password", "/api/auth/login", "/api/products"} {
		select {
		case actual := <-calls:
			if actual != expected {
				t.Fatalf("request %s, want %s", actual, expected)
			}
		default:
			t.Fatal("missing request", expected)
		}
	}
}
