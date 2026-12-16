package shop

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"strings"
	"testing"
)

func key(value rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: value, Text: string(value)} }

func TestCatalogueAndCartNavigation(t *testing.T) {
	c, _ := api.New("http://localhost:8080", "test-session")
	m := New(context.Background(), c, false)
	m.Update(result{kind: "catalogue", data: &productList{Items: []dto.Product{{ID: "id", Name: "Clavier", PriceTTCCents: 6000, Stock: 10}}}})
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(m.View().Content, "60,00 €") || m.page != "produit" {
		t.Fatal(m.View().Content)
	}
	m.Update(key('a'))
	if m.form == nil {
		t.Fatal("add quantity form missing")
	}
	m.form = nil
	m.Update(result{kind: "panier", data: &dto.Cart{Items: []dto.CartLine{{ID: "line", Name: "Clavier", Quantity: 2, SubtotalTTCCents: 12000, IsActive: true, Stock: 10}}, TotalTTCCents: 12000}})
	if !strings.Contains(m.View().Content, "120,00 €") {
		t.Fatal(m.View().Content)
	}
	m.Update(key('p'))
	if m.orders == nil {
		t.Fatal("payment module missing")
	}
	m.Update(returnToCatalogue{})
	m.Update(result{kind: "panier", data: &m.cart})
	m.Update(key('m'))
	if m.form == nil {
		t.Fatal("edit quantity form missing")
	}
}

func TestAdminAndLoginState(t *testing.T) {
	c, _ := api.New("http://localhost:8080", "")
	m := New(context.Background(), c, true)
	if m.form == nil {
		t.Fatal("login form missing")
	}
	m.form = nil
	response := &login{Token: "customer-token"}
	response.User.Role = "customer"
	m.Update(result{kind: "login", data: response})
	if m.api.Token != "" || !strings.Contains(m.status, "administrateur") {
		t.Fatal("customer accepted as admin")
	}
	m.Update(result{kind: "categories", data: &categoryList{Items: []dto.Category{{ID: "category", Name: "Livres"}}}})
	if m.form == nil {
		t.Fatal("product creation form missing")
	}
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 16})
	if m.width != 40 || m.height != 16 {
		t.Fatal("resize ignored")
	}
}
