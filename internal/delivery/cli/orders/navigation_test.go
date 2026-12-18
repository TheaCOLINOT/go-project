package orders

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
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
	mux.HandleFunc("GET /api/payments/preview", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"cart_business_id":"BSK-ABC123","version":"v1","total_ttc_cents":1299}`)
	})
	mux.HandleFunc("POST /api/payments", func(w http.ResponseWriter, r *http.Request) {
		var card dto.Payment
		if err := json.NewDecoder(r.Body).Decode(&card); err != nil || card.Version != "v1" || card.Expiry != "12/39" || card.CVC != "123" || card.Number != "4242424242424242" {
			t.Error("données de simulation incorrectes")
		}
		io.WriteString(w, `{"business_id":"CMD-ABC124","status":"paid","total_ttc_cents":1299}`)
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
	p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	p.Send(enter)
	waitFor("BSK-ABC123")
	p.Send(enter)
	waitFor("Carte fictive")
	for i, value := range []string{"4242424242424242", "12/39", "123"} {
		waitFor("focus=" + []string{"number", "expiry", "cvc"}[i])
		p.Send(tea.PasteMsg{Content: value})
		p.Send(enter)
	}
	waitFor("Confirmer le paiement simulé")
	p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	p.Send(enter)
	waitFor("Paiement validé")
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
			p.Send(response(func() tea.Cmd {
				view := m.View().Content
				if m.form != nil && m.form.GetFocusedField() != nil {
					view += "\nfocus=" + m.form.GetFocusedField().GetKey()
				}
				screen <- view
				return nil
			}))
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
	waitFor("focus=password")
	p.Send(tea.PasteMsg{Content: "motdepasse"})
	p.Send(enter)
	return p, waitFor
}

func TestAdminNavigation(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"test","user":{"email":"lea@example.org","role":"admin"}}`)
	})
	mux.HandleFunc("GET /api/admin/users", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("role") != "customer" {
			t.Error("filtre client absent")
		}
		io.WriteString(w, `[{"email":"ines@example.org","role":"customer"}]`)
	})
	mux.HandleFunc("GET /api/admin/orders/options", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("products_only") != "true" {
			t.Error("chargement des clients en double")
		}
		io.WriteString(w, `{"products":[{"business_id":"PDT-ABC123","name":"Carnet","unit_price_ttc_cents":1299,"stock":4}]}`)
	})
	var cancelled atomic.Bool
	mux.HandleFunc("POST /api/admin/orders", func(w http.ResponseWriter, r *http.Request) {
		var body dto.CreateOrder
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email != "ines@example.org" {
			t.Error("client incorrect")
		}
		io.WriteString(w, `{"business_id":"CMD-ABC125"}`)
	})
	mux.HandleFunc("GET /api/admin/orders/CMD-ABC125", func(w http.ResponseWriter, r *http.Request) {
		if cancelled.Load() {
			io.WriteString(w, `{"business_id":"CMD-ABC125","status":"cancelled","cancellation_reason":"Doublon"}`)
			return
		}
		io.WriteString(w, `{"business_id":"CMD-ABC125","status":"pending"}`)
	})
	mux.HandleFunc("PATCH /api/admin/orders/CMD-ABC125/status", func(w http.ResponseWriter, r *http.Request) {
		var body dto.StatusUpdate
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Status != "cancelled" || body.Reason != "Doublon" {
			t.Error("annulation incorrecte")
		}
		cancelled.Store(true)
		w.WriteHeader(http.StatusNoContent)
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
	p.Send(enter)
	waitFor("En attente")
	p.Send(enter)
	waitFor("Nouveau statut")
	p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	p.Send(enter)
	waitFor("Motif visible")
	p.Send(tea.PasteMsg{Content: "Doublon"})
	p.Send(enter)
	waitFor("Doublon")
}
