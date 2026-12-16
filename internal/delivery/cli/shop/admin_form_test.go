package shop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
)

func TestAdministratorFormSubmitsExactUnits(t *testing.T) {
	created := make(chan dto.CreateProduct, 1)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == "POST" && r.URL.Path == "/api/admin/products" {
			var input dto.CreateProduct
			if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
				t.Error(err)
			}
			created <- input
			w.WriteHeader(201)
			io.WriteString(w, `{"name":"Clavier"}`)
			return
		}
		io.WriteString(w, `{"items":[]}`)
	}))
	defer backend.Close()
	c, _ := api.New(backend.URL, "admin-token")
	m := New(context.Background(), c, true)
	const category = "550e8400-e29b-41d4-a716-446655440000"
	m.categories = []dto.Category{{ID: category, Name: "Informatique"}}
	m.productForm()
	p := tea.NewProgram(m, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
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
			t.Error("form program did not exit")
		}
	}()
	p.Send(tea.WindowSizeMsg{Width: 100, Height: 40})
	time.Sleep(30 * time.Millisecond) // Let Huh's asynchronous focus command complete.
	input := func(value string) {
		p.Send(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
		p.Send(tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl})
		p.Send(tea.PasteMsg{Content: value})
		p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
		time.Sleep(30 * time.Millisecond)
	}
	input("Clavier")
	input("Description")
	p.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	time.Sleep(30 * time.Millisecond)
	input("5000")
	input("2000")
	input("12")
	select {
	case value := <-created:
		if value.Name != "Clavier" || value.CategoryID != category || value.PriceHTCents == nil || *value.PriceHTCents != 5000 || value.VATRateBasisPoints == nil || *value.VATRateBasisPoints != 2000 || value.Stock == nil || *value.Stock != 12 {
			data, _ := json.Marshal(value)
			t.Fatalf("wrong submitted product: %s", data)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("form did not submit product")
	}
}
