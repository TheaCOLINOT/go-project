package orders

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
)

func TestReceipt(t *testing.T) {
	text := receipt([]dto.Line{{Name: "Cahier", Quantity: 2, PriceTTC: 151}}, 302)
	for _, value := range []string{"Cahier", "2 × 1,51 €", "3,02 €", "Livraison offerte"} {
		if !strings.Contains(text, value) {
			t.Error(text)
		}
	}
}

func TestSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer abc" {
			t.Error("missing token")
		}
		switch r.URL.Path {
		case "/api/orders":
			http.Error(w, `{"error":"indisponible"}`, 409)
		case "/api/auth/logout":
			w.WriteHeader(204)
		default:
			t.Error(r.URL.Path)
		}
	}))
	defer server.Close()
	t.Setenv("API_URL", server.URL)
	m := NewClient()
	m.api.token = "abc"
	err := m.api.request(context.Background(), "GET", "/orders", nil, nil)
	if err == nil || err.Error() != "indisponible" {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil || m.api.token != "" {
		t.Fatal(err)
	}
}
