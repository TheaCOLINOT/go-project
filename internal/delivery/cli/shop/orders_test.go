package shop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
)

type screenQuery chan string
type observedShop struct{ *Model }

func (m observedShop) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if reply, ok := msg.(screenQuery); ok {
		if m.busy {
			reply <- "Chargement"
			return m, nil
		}
		reply <- m.View().Content
		return m, nil
	}
	_, cmd := m.Model.Update(msg)
	return m, cmd
}

func TestCataloguePaymentAndReturnUseSameSession(t *testing.T) {
	var paid atomic.Bool
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer shared-session" {
			t.Error("catalogue session not reused")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/products":
			io.WriteString(w, `{"items":[{"id":"id","name":"Clavier fusion","price_ttc_cents":6000,"stock":10}]}`)
		case "GET /api/cart":
			io.WriteString(w, `{"items":[{"id":"line","name":"Clavier fusion","quantity":2,"is_active":true,"stock":10,"subtotal_ttc_cents":12000}],"total_ttc_cents":12000}`)
		case "GET /api/payments/preview":
			io.WriteString(w, `{"cart_business_id":"BSK-ABC123","version":"v1","items":[{"name":"Clavier fusion","quantity":2,"unit_price_ttc_cents":6000}],"total_ttc_cents":12000}`)
		case "POST /api/payments":
			var input dto.Payment
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Version != "v1" || input.Number != "4242424242424242" || input.Expiry != "12/39" || input.CVC != "123" {
				t.Error("invalid simulated payment")
			}
			paid.Store(true)
			w.WriteHeader(201)
			io.WriteString(w, `{"business_id":"CMD-ABC123","status":"paid","total_ttc_cents":12000}`)
		case "GET /api/orders/CMD-ABC123":
			io.WriteString(w, `{"business_id":"CMD-ABC123","status":"paid","total_ttc_cents":12000,"items":[{"name":"Clavier fusion","quantity":2,"unit_price_ttc_cents":6000}]}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer backend.Close()
	c, err := api.New(backend.URL, "shared-session")
	if err != nil {
		t.Fatal(err)
	}
	m := New(context.Background(), c, false)
	p := tea.NewProgram(observedShop{m}, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
	finished := make(chan error, 1)
	go func() { _, err := p.Run(); finished <- err }()
	defer func() {
		p.Quit()
		select {
		case err := <-finished:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(5 * time.Second):
			t.Error("interface did not exit")
		}
	}()
	wait := func(value string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		last := ""
		for time.Now().Before(deadline) {
			reply := make(screenQuery, 1)
			p.Send(reply)
			select {
			case last = <-reply:
			case <-time.After(time.Second):
				t.Fatal("interface did not respond")
			}
			if strings.Contains(last, value) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("missing %q: %s", value, last)
	}
	p.Send(tea.WindowSizeMsg{Width: 100, Height: 30})
	wait("Clavier fusion")
	p.Send(key('b'))
	wait("120,00")
	p.Send(key('p'))
	wait("Entrée · payer")
	p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("Carte fictive")
	for _, value := range []string{"4242424242424242", "12/39", "123"} {
		time.Sleep(30 * time.Millisecond)
		p.Send(tea.PasteMsg{Content: value})
		p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	}
	wait("Confirmer le paiement simulé")
	p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("Paiement validé")
	if !paid.Load() {
		t.Fatal("payment not submitted")
	}
	p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("Suivi de la commande")
	p.Send(tea.KeyPressMsg{Code: tea.KeyEsc})
	wait("Retour au catalogue")
	p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	wait("E-commerce")
	p.Send(key('o'))
	wait("Mes commandes")
}
