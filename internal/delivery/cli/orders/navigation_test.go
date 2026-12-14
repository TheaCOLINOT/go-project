package orders

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestClientNavigation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"test","user":{"email":"lea@example.org","role":"customer"}}`)
	})
	mux.HandleFunc("GET /api/orders", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[{"business_id":"CMD-ABC123","status":"paid","total_ttc_cents":1299}]`)
	})
	mux.HandleFunc("GET /api/orders/CMD-ABC123", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"business_id":"CMD-ABC123","status":"paid","total_ttc_cents":1299,"items":[{"name":"Carnet","quantity":1,"unit_price_ttc_cents":1299}]}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Setenv("API_URL", server.URL)
	m := NewClient()
	p := tea.NewProgram(m, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
	go p.Run()
	defer p.Kill()
	waitFor := func(want string) {
		t.Helper()
		var last string
		deadline := time.After(3 * time.Second)
		for {
			screen := make(chan string, 1)
			p.Send(response(func() tea.Cmd { screen <- m.View().Content; return nil }))
			select {
			case last = <-screen:
				if strings.Contains(last, want) {
					return
				}
			case <-deadline:
				t.Fatalf("écran attendu %q, reçu %s", want, last)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	waitFor("Connexion")
	p.Send(tea.PasteMsg{Content: "lea@example.org"})
	p.Send(enter)
	p.Send(tea.PasteMsg{Content: "motdepasse"})
	p.Send(enter)
	waitFor("Mes commandes")
	p.Send(enter)
	waitFor("CMD-ABC123")
	p.Send(enter)
	waitFor("Carnet")
	p.Send(tea.KeyPressMsg{Code: tea.KeyEsc})
	waitFor("Payer mon panier")
}
