package orders

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/domain/order"
)

func NewAdmin() *Model { return newModel(true) }

func (m *Model) adminMenu() tea.Cmd {
	choices := []huh.Option[string]{
		huh.NewOption("Toutes les commandes", "list"),
		huh.NewOption("Créer une commande", "new"),
	}
	if m.back != nil {
		choices = append(choices, huh.NewOption("Retour au catalogue", "back"))
	}
	choices = append(choices, huh.NewOption("Déconnexion", "quit"))
	return m.showForm("Suivi des commandes", func(f *huh.Form) tea.Cmd {
		switch f.GetString("action") {
		case "list":
			return m.list()
		case "new":
			return request(m, "GET", "/admin/users?role=customer", nil, m.chooseCustomer)
		case "back":
			return m.back()
		default:
			return tea.Quit
		}
	}, huh.NewSelect[string]().Key("action").Options(choices...))
}

func (m *Model) chooseCustomer(accounts []dto.User) tea.Cmd {
	if len(accounts) == 0 {
		m.notice = "Aucun compte client disponible."
		return m.home()
	}
	customers := make([]huh.Option[string], 0, len(accounts))
	for _, account := range accounts {
		customers = append(customers, huh.NewOption(clean(account.Email), account.Email))
	}
	return m.showForm("Choisir un client", func(f *huh.Form) tea.Cmd {
		email := f.GetString("email")
		return request(m, "GET", "/admin/orders/options?products_only=true", nil, func(opts dto.Options) tea.Cmd {
			return m.chooseProducts(email, opts.Products)
		})
	}, huh.NewSelect[string]().Key("email").Options(customers...).Height(min(len(customers), m.height-2)))
}

func (m *Model) chooseProducts(email string, products []dto.ProductChoice) tea.Cmd {
	if len(products) == 0 {
		m.notice = "Aucun produit en stock."
		return m.home()
	}
	choices := make([]huh.Option[string], 0, len(products))
	for _, p := range products {
		label := fmt.Sprintf("%s · %s · %s  (%d en stock)", clean(p.Name), p.Code, money(p.Price), p.Stock)
		choices = append(choices, huh.NewOption(label, p.Code))
	}
	return m.showForm("Articles pour "+clean(email), func(f *huh.Form) tea.Cmd {
		selected, _ := f.Get("products").([]string)
		return m.quantities(email, products, selected)
	}, huh.NewMultiSelect[string]().Key("products").Title("Espace · sélectionner").
		Options(choices...).Height(m.height-1).Validate(func(values []string) error {
		if len(values) == 0 {
			return errors.New("sélectionnez un article")
		}
		return nil
	}))
}

func (m *Model) quantities(email string, products []dto.ProductChoice, selected []string) tea.Cmd {
	byCode := make(map[string]dto.ProductChoice, len(products))
	for _, p := range products {
		byCode[p.Code] = p
	}
	var fields []huh.Field
	for _, code := range selected {
		p := byCode[code]
		value := "1"
		fields = append(fields, huh.NewInput().Key(code).Title(clean(p.Name)).Value(&value).Validate(func(s string) error {
			q, err := strconv.Atoi(s)
			if err != nil || q < 1 || q > p.Stock {
				return fmt.Errorf("quantité attendue entre 1 et %d", p.Stock)
			}
			return nil
		}))
	}
	return m.showForm("Quantités", func(f *huh.Form) tea.Cmd {
		body := dto.CreateOrder{Email: email}
		var items []dto.Line
		var prices []order.OrderItem
		for _, code := range selected {
			p := byCode[code]
			qty, err := strconv.Atoi(f.GetString(code))
			if err != nil {
				m.notice = "Quantité invalide"
				return m.home()
			}
			body.Items = append(body.Items, dto.Selection{Code: code, Quantity: qty})
			items = append(items, dto.Line{Name: p.Name, PriceTTC: p.Price, Quantity: qty})
			prices = append(prices, order.OrderItem{Quantity: qty, UnitPriceTTCCents: p.Price})
		}
		total, err := order.Total(prices)
		if err != nil {
			m.notice = err.Error()
			return m.home()
		}
		return m.showPage("Commande pour "+clean(email), receipt(items, total), "Entrée · créer   ", func() tea.Cmd {
			return request(m, "POST", "/admin/orders", body, func(o dto.Order) tea.Cmd { return m.details(o.Code) })
		})
	}, fields...)
}

func (m *Model) changeStatus(d dto.OrderDetails) tea.Cmd {
	choices := []huh.Option[string]{}
	for _, s := range order.Next(d.Status) {
		choices = append(choices, huh.NewOption(statusLabel(s), s))
	}
	return m.showForm("Nouveau statut · "+d.Code, func(f *huh.Form) tea.Cmd {
		next := f.GetString("status")
		if next == order.Cancelled {
			return m.showForm("Annulation de "+d.Code, func(f *huh.Form) tea.Cmd {
				return m.saveStatus(d.Code, next, f.GetString("reason"))
			}, huh.NewInput().Title("Motif visible par le client").Key("reason").CharLimit(500).Validate(func(value string) error {
				if strings.TrimSpace(value) == "" {
					return errors.New("motif obligatoire")
				}
				return nil
			}))
		}
		return m.saveStatus(d.Code, next, "")
	}, huh.NewSelect[string]().Key("status").Options(choices...))
}

func (m *Model) saveStatus(code, status, reason string) tea.Cmd {
	body := dto.StatusUpdate{Status: status, Reason: reason}
	return request(m, "PATCH", "/admin/orders/"+url.PathEscape(code)+"/status", body, func(_ struct{}) tea.Cmd { return m.details(code) })
}
