package orders

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
	"github.com/TheaCOLINOT/go-project/internal/domain/order"
	"github.com/TheaCOLINOT/go-project/internal/domain/user"
)

func (m *Model) login() tea.Cmd {
	return m.showForm("Connexion", func(form *huh.Form) tea.Cmd {
		body := map[string]string{"email": strings.TrimSpace(form.GetString("email")), "password": form.GetString("password")}
		return request(m, "POST", "/auth/login", body, func(session loginResponse) tea.Cmd {
			m.api.token = session.Token
			if m.admin && session.User.Role != user.RoleAdmin {
				client := m.api
				m.api.token = ""
				m.loading = true
				return func() tea.Msg {
					_ = client.request(context.Background(), "POST", "/auth/logout", nil, nil)
					return response(func() tea.Cmd {
						m.loading = false
						m.notice = "Ce compte ne dispose pas des droits administrateur."
						return m.login()
					})
				}
			}
			m.email = session.User.Email
			m.notice = ""
			return m.home()
		})
	},
		huh.NewInput().Key("email").Title("Adresse e-mail"),
		huh.NewInput().Key("password").Title("Mot de passe").EchoMode(huh.EchoModePassword),
	)
}

func (m *Model) home() tea.Cmd {
	if m.api.token == "" {
		return m.login()
	}
	if m.admin {
		return m.adminMenu()
	}
	choices := []huh.Option[string]{
		huh.NewOption("Mes commandes", "list"),
		huh.NewOption("Payer mon panier", "pay"),
	}
	if m.back != nil {
		choices = append(choices, huh.NewOption("Retour au catalogue", "back"))
	}
	choices = append(choices, huh.NewOption("Déconnexion", "quit"))
	return m.showForm("Mes achats", func(f *huh.Form) tea.Cmd {
		switch f.GetString("action") {
		case "list":
			return m.list()
		case "pay":
			return m.preview()
		case "back":
			return m.back()
		default:
			return tea.Quit
		}
	}, huh.NewSelect[string]().Key("action").Options(choices...))
}

func (m *Model) orderPath() string {
	if m.admin {
		return "/admin/orders"
	}
	return "/orders"
}

func (m *Model) list() tea.Cmd {
	return request(m, "GET", m.orderPath(), nil, func(orders []dto.Order) tea.Cmd {
		if len(orders) == 0 {
			m.notice = "Aucune commande pour le moment."
			return m.home()
		}
		choices := make([]huh.Option[string], 0, len(orders))
		for _, o := range orders {
			label := fmt.Sprintf("%s   %s   %-20s  %s", o.Code, o.CreatedAt.Local().Format("02/01/06"), statusLabel(o.Status), money(o.Total))
			if m.admin {
				label += "   " + clean(o.Email)
			}
			choices = append(choices, huh.NewOption(label, o.Code))
		}
		return m.showForm("Commandes", func(f *huh.Form) tea.Cmd {
			return m.details(f.GetString("order"))
		}, huh.NewSelect[string]().Key("order").Options(choices...).Height(min(len(choices), m.height-2)))
	})
}

func (m *Model) details(code string) tea.Cmd {
	return request(m, "GET", m.orderPath()+"/"+url.PathEscape(code), nil, func(d dto.OrderDetails) tea.Cmd {
		text := d.CreatedAt.Local().Format("02/01/2006 à 15:04") + "   ·   " + statusLabel(d.Status) + "\n"
		if m.admin {
			text += "Client · " + clean(d.Email) + "\n"
		}
		if d.Reason != nil {
			text += "Motif d’annulation — " + clean(*d.Reason) + "\n"
		}
		text += "\n" + receipt(d.Items, d.Total) + "\n\nSuivi de la commande"
		for _, change := range d.History {
			text += "\n" + change.At.Local().Format("02/01/06 15:04") + "   " + statusLabel(change.Status)
		}
		if m.admin && len(order.Next(d.Status)) > 0 {
			return m.showPage(d.Code, text, "Entrée · modifier le statut   ", func() tea.Cmd { return m.changeStatus(d) })
		}
		return m.showPage(d.Code, text, "Entrée · liste   ", m.list)
	})
}

func receipt(items []dto.Line, total int64) string {
	var out strings.Builder
	for _, item := range items {
		fmt.Fprintf(&out, "%s\n  %d × %s TTC     %s\n", clean(item.Name), item.Quantity, money(item.PriceTTC),
			money(int64(item.Quantity)*item.PriceTTC))
	}
	out.WriteString("\nLivraison offerte\n")
	out.WriteString(color("#8CEAD3").Bold(true).Render("Total TTC   " + money(total)))
	return out.String()
}

func statusLabel(status string) string {
	switch status {
	case "pending":
		return "En attente"
	case "paid":
		return "Payée"
	case "shipping":
		return "En cours de livraison"
	case "delivered":
		return "Livrée"
	case "cancelled":
		return "Annulée"
	default:
		return clean(status)
	}
}

func (m *Model) preview() tea.Cmd {
	return request(m, "GET", "/payments/preview", nil, func(p dto.Preview) tea.Cmd {
		return m.showPage("Panier "+p.CartCode, receipt(p.Items, p.Total), "Entrée · payer   ", func() tea.Cmd { return m.card(p) })
	})
}

func (m *Model) card(p dto.Preview) tea.Cmd {
	return m.showForm("Paiement simulé · "+money(p.Total), func(f *huh.Form) tea.Cmd {
		body := dto.Payment{Version: p.Version, Number: f.GetString("number"), Expiry: f.GetString("expiry"), CVC: f.GetString("cvc")}
		return m.showForm("Confirmer le paiement simulé", func(confirm *huh.Form) tea.Cmd {
			if confirm.GetString("choice") != "pay" {
				return m.home()
			}
			return request(m, "POST", "/payments", body, func(o dto.Order) tea.Cmd {
				return m.showPage("Paiement validé", o.Code+"   ·   "+money(o.Total), "Entrée · voir la commande   ", func() tea.Cmd { return m.details(o.Code) })
			})
		}, huh.NewSelect[string]().Key("choice").Options(huh.NewOption("Annuler", "cancel"), huh.NewOption("Payer "+money(p.Total), "pay")))
	},
		huh.NewInput().Key("number").Title("Carte fictive uniquement").Placeholder("4242 4242 4242 4242").EchoMode(huh.EchoModePassword),
		huh.NewInput().Key("expiry").Title("Expiration (MM/AA)").CharLimit(5),
		huh.NewInput().Key("cvc").Title("CVC fictif").CharLimit(4).EchoMode(huh.EchoModePassword),
	)
}
