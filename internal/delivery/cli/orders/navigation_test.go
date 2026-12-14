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
	p, waitFor := startScreen(t, mux, NewClient())
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	waitFor("Mes commandes")
	p.Send(enter)
	waitFor("CMD-ABC123")
	p.Send(enter)
	waitFor("Carnet")
	p.Send(tea.KeyPressMsg{Code: tea.KeyEsc})
	waitFor("Payer mon panier")
}

func startScreen(t *testing.T, mux *http.ServeMux, m *Model) (*tea.Program, func(string)) {
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	t.Setenv("API_URL", server.URL)
	m.api = newClient()
	p := tea.NewProgram(m, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
	go p.Run()
	t.Cleanup(p.Kill)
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
	return p, waitFor
}

func TestAdminNavigation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"test","user":{"email":"lea@example.org","role":"admin"}}`)
	})
	mux.HandleFunc("GET /api/admin/orders/options", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"customers":["ines@example.org"],"products":[{"business_id":"PDT-ABC123","name":"Carnet","unit_price_ttc_cents":1299,"stock":4}]}`)
	})
	p, waitFor := startScreen(t, mux, NewAdmin())
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	waitFor("Créer une commande")
	p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	p.Send(enter)
	waitFor("Choisir un client")
	p.Send(enter)
	waitFor("Carnet")
	p.Send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	p.Send(enter)
	waitFor("Quantités")
	p.Send(enter)
	waitFor("Total TTC")
}
