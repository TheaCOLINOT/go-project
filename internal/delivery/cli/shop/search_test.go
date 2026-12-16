package shop

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
)

func TestSearchSelectsCategoryByName(t *testing.T) {
	const id = "550e8400-e29b-41d4-a716-446655440000"
	var selected atomic.Bool
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/categories" {
			io.WriteString(w, `{"items":[{"id":"`+id+`","name":"Informatique"}]}`)
			return
		}
		if r.URL.Query().Get("category_id") == id {
			selected.Store(true)
		}
		io.WriteString(w, `{"items":[]}`)
	}))
	defer backend.Close()
	c, _ := api.New(backend.URL, "session")
	m := New(context.Background(), c, false)
	p := tea.NewProgram(observedShop{m}, tea.WithInput(nil), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
	finished := make(chan error, 1)
	go func() { _, err := p.Run(); finished <- err }()
	defer func() { p.Quit(); <-finished }()
	wait := func(value string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			reply := make(screenQuery, 1)
			p.Send(reply)
			if strings.Contains(<-reply, value) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("missing %s", value)
	}
	p.Send(tea.WindowSizeMsg{Width: 100, Height: 40})
	wait("Aucun article")
	p.Send(key('/'))
	wait("Catégorie")
	enter := tea.KeyPressMsg{Code: tea.KeyEnter}
	for i := 0; i < 2; i++ {
		p.Send(enter)
		time.Sleep(30 * time.Millisecond)
	}
	wait("Informatique")
	p.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	p.Send(enter)
	for i := 0; i < 4; i++ {
		time.Sleep(30 * time.Millisecond)
		p.Send(enter)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !selected.Load() {
		time.Sleep(10 * time.Millisecond)
	}
	if !selected.Load() {
		t.Fatal("selected category UUID not sent to API")
	}
}
