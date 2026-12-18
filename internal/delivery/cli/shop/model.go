// Package shop contains reusable catalogue/cart UI for local and SSH sessions.
package shop

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/orders"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/styles"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
)

type result struct {
	kind string
	data any
	err  error
}
type login struct {
	Token string `json:"access_token"`
	User  struct {
		ID    string `json:"id"`
		Role  string `json:"role"`
		Email string `json:"email"`
	} `json:"user"`
}
type productList struct {
	Items []dto.Product `json:"items"`
}
type categoryList struct {
	Items []dto.Category `json:"items"`
}

type signedOut struct {
	notice string
	err    error
}

// Model owns all state for exactly one terminal user.
type Model struct {
	ctx                   context.Context
	api                   *api.Client
	admin                 bool
	page                  string
	products              []dto.Product
	categories            []dto.Category
	cart                  dto.Cart
	detail                dto.Product
	cursor, width, height int
	status                string
	busy                  bool
	spinner               spinner.Model
	form                  *huh.Form
	submit                func() tea.Cmd
	filter                string
	orders                *orders.Model
	userID                string
	email                 string
	ownsToken             bool
	pendingEmail          string
	users                 []dto.User
	selectedUser          dto.User
	// DisableLogin preserves the identity already authenticated by SSH.
	DisableLogin bool
}

// New builds the same UI for stdin/stdout or a remote SSH PTY.
func New(ctx context.Context, c *api.Client, admin bool) *Model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	m := &Model{ctx: ctx, api: c, admin: admin, page: "catalogue", width: 80, height: 24, spinner: s}
	if c.Token == "" {
		m.welcomeForm()
	}
	return m
}

func (m *Model) Init() tea.Cmd {
	if m.form != nil {
		return m.form.Init()
	}
	return m.loadCatalogue()
}

func (m *Model) call(kind, method, path string, body, output any) tea.Cmd {
	client := m.api
	ctx := m.ctx
	return func() tea.Msg { err := client.Do(ctx, method, path, body, output); return result{kind, output, err} }
}

func (m *Model) loadCatalogue() tea.Cmd {
	m.busy = true
	return tea.Batch(m.spinner.Tick, m.call("catalogue", "GET", "/api/products"+m.filter, nil, &productList{}))
}
func (m *Model) loadCart() tea.Cmd {
	m.busy = true
	return tea.Batch(m.spinner.Tick, m.call("panier", "GET", "/api/cart", nil, &dto.Cart{}))
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
		return m, tea.Quit
	}
	if response, ok := msg.(signedOut); ok {
		m.busy = false
		m.welcomeForm()
		m.status = response.notice
		if response.err != nil {
			m.status += " Déconnexion serveur non confirmée : " + response.err.Error()
		}
		return m, m.form.Init()
	}
	if _, ok := msg.(returnToCatalogue); ok {
		m.orders = nil
		return m, m.loadCatalogue()
	}
	if m.orders != nil {
		if size, ok := msg.(tea.WindowSizeMsg); ok {
			m.width, m.height = size.Width, size.Height
		}
		_, cmd := m.orders.Update(msg)
		return m, cmd
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		if size.Width > 0 {
			m.width = size.Width
		}
		if size.Height > 0 {
			m.height = size.Height
		}
		if m.form != nil {
			m.form.WithWidth(max(20, min(80, m.width-4)))
			_, cmd := m.form.Update(tea.WindowSizeMsg{Width: m.width, Height: max(6, m.height-6)})
			return m, cmd
		}
		return m, nil
	}
	if response, ok := msg.(result); ok {
		m.busy = false
		if response.err != nil {
			m.status = response.err.Error()
			if failure, ok := response.err.(*api.Error); ok && failure.Status == 401 && m.api.Token != "" {
				m.clearSession()
				m.status = "Session expirée ou révoquée. Reconnecte-toi."
				return m, m.welcomeForm()
			}
			if response.kind == "login" {
				m.loginForm()
				return m, m.form.Init()
			}
			if response.kind == "registered" || response.kind == "confirmed" || response.kind == "resent" || response.kind == "forgot" || response.kind == "reset" {
				return m, m.welcomeForm()
			}
			if strings.HasPrefix(response.kind, "user") {
				return m, m.usersForm()
			}
			return m, nil
		}
		m.status = ""
		switch response.kind {
		case "users":
			m.users = *response.data.(*[]dto.User)
			return m, m.usersForm()
		case "userDetail":
			m.selectedUser = *response.data.(*dto.User)
			return m, m.userActions()
		case "userSaved":
			if u := response.data.(*dto.User); u.ID == m.userID && m.userID != "" {
				oldClient := m.api
				m.clearSession()
				m.busy = true
				return m, revokeSession(oldClient, "Compte modifié. Reconnecte-toi.")
			}
			m.status = "Utilisateur enregistré."
			return m, m.loadUsers()
		case "userDeleted":
			m.status = "Compte supprimé ; commandes conservées."
			return m, m.loadUsers()
		case "registered":
			m.status = "Compte créé. Saisis le code reçu par e-mail pour le confirmer."
			return m, m.confirmForm(m.pendingEmail)
		case "confirmed":
			m.status = "Compte confirmé. Tu peux te connecter."
			m.loginForm()
			return m, m.form.Init()
		case "resent":
			m.status = "Un nouveau code a été envoyé."
			return m, m.confirmForm(m.pendingEmail)
		case "forgot":
			m.status = "Si le compte existe, un code a été envoyé par e-mail."
			return m, m.resetForm(m.pendingEmail)
		case "reset":
			m.status = "Mot de passe modifié. Tu peux te connecter."
			m.loginForm()
			return m, m.form.Init()
		case "catalogue":
			m.products = response.data.(*productList).Items
			m.page = "catalogue"
			m.cursor = 0
		case "panier":
			m.cart = *response.data.(*dto.Cart)
			m.page = "panier"
			m.cursor = 0
		case "login":
			value := response.data.(*login)
			if m.admin && value.User.Role != "admin" {
				m.status = "Ce compte n’a pas le rôle administrateur."
				m.busy = true
				return m, revokeSession(m.api.WithToken(value.Token), m.status)
			}
			m.api = m.api.WithToken(value.Token)
			m.userID = value.User.ID
			m.email, m.ownsToken = value.User.Email, true
			return m, m.loadCatalogue()
		case "categories":
			m.categories = response.data.(*categoryList).Items
			return m, m.productForm()
		case "searchCategories":
			m.categories = response.data.(*categoryList).Items
			return m, m.searchForm()
		case "created":
			m.status = "Produit créé."
			return m, m.loadCatalogue()
		case "deleted":
			return m, m.loadCart()
		}
		return m, nil
	}
	if m.busy {
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}
	if m.form != nil {
		if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "esc" {
			m.form, m.submit = nil, nil
			m.status = "Saisie annulée."
			if m.api.Token == "" {
				return m, m.welcomeForm()
			}
			return m, m.loadCatalogue()
		}
		updated, cmd := m.form.Update(msg)
		if form, ok := updated.(*huh.Form); ok {
			m.form = form
		}
		if m.form.State == huh.StateCompleted {
			submit := m.submit
			m.form = nil
			m.submit = nil
			m.busy = true
			return m, tea.Batch(m.spinner.Tick, submit())
		}
		if m.form.State == huh.StateAborted {
			m.form = nil
			m.status = "Saisie annulée."
			if m.api.Token == "" {
				return m, m.welcomeForm()
			}
			return m, nil
		}
		return m, cmd
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	if m.api.Token == "" && key.String() != "q" {
		return m, m.welcomeForm()
	}
	switch key.String() {
	case "u":
		if m.admin {
			return m, m.loadUsers()
		}
	case "q":
		return m, tea.Quit
	case "l":
		if m.DisableLogin {
			m.status = "Pour changer de compte, ferme cette connexion SSH puis reconnecte-toi."
			return m, nil
		}
		oldClient := m.api
		m.clearSession()
		m.busy = true
		return m, tea.Batch(m.spinner.Tick, revokeSession(oldClient, ""))
	case "c":
		return m, m.loadCatalogue()
	case "b":
		if !m.admin {
			return m, m.loadCart()
		}
	case "r":
		if m.page == "panier" {
			return m, m.loadCart()
		}
		return m, m.loadCatalogue()
	case "/":
		m.busy = true
		return m, tea.Batch(m.spinner.Tick, m.call("searchCategories", "GET", "/api/categories", nil, &categoryList{}))
	case "n":
		if m.admin {
			m.busy = true
			return m, tea.Batch(m.spinner.Tick, m.call("categories", "GET", "/api/categories", nil, &categoryList{}))
		}
	case "up", "k":
		m.cursor = max(0, m.cursor-1)
	case "down", "j":
		m.cursor = min(max(0, m.count()-1), m.cursor+1)
	case "enter":
		if m.page == "catalogue" && len(m.products) > 0 {
			m.detail = m.products[m.cursor]
			m.page = "produit"
			m.cursor = 0
		}
	case "esc":
		if m.page == "produit" {
			m.page = "catalogue"
			m.cursor = 0
		}
	case "a":
		if !m.admin && m.page == "produit" {
			return m, m.quantityForm(false)
		}
	case "m":
		if m.page == "panier" && len(m.cart.Items) > 0 {
			return m, m.quantityForm(true)
		}
	case "d":
		if m.page == "panier" && len(m.cart.Items) > 0 {
			line := m.cart.Items[m.cursor]
			m.busy = true
			return m, tea.Batch(m.spinner.Tick, m.call("deleted", "DELETE", "/api/cart/items/"+line.ID, nil, nil))
		}
	case "p":
		if !m.admin && m.page == "panier" {
			return m, m.openOrders(true)
		}
	case "o":
		return m, m.openOrders(false)
	}
	return m, nil
}

func (m *Model) count() int {
	if m.page == "panier" {
		return len(m.cart.Items)
	}
	return len(m.products)
}

func (m *Model) View() tea.View {
	if m.orders != nil {
		return m.orders.View()
	}
	role := "Client"
	if m.admin {
		role = "Administration"
	}
	title := styles.Title.Render("E-commerce · " + role + " · " + m.page)
	if m.form != nil {
		notice := ""
		if m.status != "" {
			notice = styles.Failure.Render(m.status) + "\n\n"
		}
		return terminalView(title + "\n\n" + notice + m.form.View() + "\nÉchap : retour · Ctrl+C : quitter")
	}
	if m.busy {
		return terminalView(title + "\n\n" + m.spinner.View() + " Chargement…")
	}
	var body strings.Builder
	if m.status != "" {
		body.WriteString(styles.Failure.Render(m.status) + "\n\n")
	}
	if m.page == "produit" {
		p := m.detail
		description := ""
		if p.Description != nil {
			description = *p.Description
		}
		fmt.Fprintf(&body, "%s · %s\n%s\nHT : %s · TVA : %.2f %%\nTTC : %s · Stock : %d\n\n", p.Name, p.BusinessID, description, styles.Money(p.PriceHTCents), float64(p.VATRateBasisPoints)/100, styles.Money(p.PriceTTCCents), p.Stock)
		if !m.admin {
			body.WriteString("a : ajouter au panier · ")
		}
		body.WriteString("Échap : retour\n")
	} else {
		if m.page == "panier" {
			code := "Aucun panier enregistré"
			if m.cart.BusinessID != nil {
				code = "Panier " + *m.cart.BusinessID
			}
			body.WriteString(code + "\n\n")
		}
		count := m.count()
		visible := max(1, m.height-10)
		start := max(0, m.cursor-visible+1)
		end := min(count, start+visible)
		if count == 0 {
			body.WriteString("Aucun article.\n")
		}
		for i := start; i < end; i++ {
			text := ""
			if m.page == "panier" {
				l := m.cart.Items[i]
				availability := ""
				if !l.IsActive || l.Quantity > l.Stock {
					availability = " · indisponible pour paiement"
				}
				text = fmt.Sprintf("%s × %d · %s%s", l.Name, l.Quantity, styles.Money(l.SubtotalTTCCents), availability)
			} else {
				p := m.products[i]
				text = fmt.Sprintf("%s · %s · stock %d", p.Name, styles.Money(p.PriceTTCCents), p.Stock)
			}
			if i == m.cursor {
				text = styles.Selected.Render("> " + text)
			} else {
				text = "  " + text
			}
			body.WriteString(text + "\n")
		}
		if m.page == "panier" {
			body.WriteString("\nTotal TTC : " + styles.Money(m.cart.TotalTTCCents) + "\nm : quantité · d : supprimer · p : paiement\n")
		}
	}
	help := "↑/↓ : sélection · Entrée : fiche · / : rechercher · c : catalogue\n"
	if m.admin {
		help += "n : créer un produit · u : utilisateurs"
	} else {
		help += "b : panier"
	}
	help += " · o : commandes · r : actualiser\n"
	if !m.DisableLogin {
		help += "l : changer de compte · "
	}
	help += "q : quitter"
	return terminalView(title + "\n\n" + body.String() + "\n" + styles.Muted.Render(help))
}

type returnToCatalogue struct{}

func (m *Model) openOrders(payment bool) tea.Cmd {
	m.orders = orders.NewSession(m.ctx, m.api.BaseURL, m.api.Token, m.email, m.admin, func() tea.Cmd {
		return func() tea.Msg { return returnToCatalogue{} }
	})
	m.orders.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	if payment {
		return m.orders.Payment()
	}
	return m.orders.Init()
}

// Close revokes only sessions opened by this interface.
func (m *Model) Close() error {
	if !m.ownsToken || m.api.Token == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := m.api.Do(ctx, "POST", "/api/auth/logout", nil, nil)
	m.api = m.api.WithToken("")
	m.ownsToken = false
	return err
}

func terminalView(content string) tea.View {
	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func revokeSession(client *api.Client, notice string) tea.Cmd {
	return func() tea.Msg {
		var err error
		if client.Token != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			err = client.Do(ctx, "POST", "/api/auth/logout", nil, nil)
			if failure, ok := err.(*api.Error); ok && failure.Status == 401 {
				err = nil
			}
		}
		return signedOut{notice: notice, err: err}
	}
}

func (m *Model) setForm(form *huh.Form, submit func() tea.Cmd) tea.Cmd {
	m.form = form.WithWidth(max(20, min(80, m.width-4)))
	m.submit = submit
	_, resize := m.form.Update(tea.WindowSizeMsg{Width: m.width, Height: max(6, m.height-6)})
	return tea.Batch(m.form.Init(), resize)
}

func (m *Model) loginForm() {
	m.page = "Connexion"
	var email, password string
	m.setForm(huh.NewForm(huh.NewGroup(huh.NewInput().Title("Adresse e-mail").Value(&email), huh.NewInput().Title("Mot de passe").EchoMode(huh.EchoModePassword).Value(&password))), func() tea.Cmd {
		body := map[string]string{"email": email, "password": password}
		password = ""
		return m.call("login", "POST", "/api/auth/login", body, &login{})
	})
}

func positive(value string) error {
	n, err := strconv.ParseInt(value, 10, 32)
	if err != nil || n <= 0 {
		return fmt.Errorf("saisis un entier positif")
	}
	return nil
}
func nonNegative(value string) error {
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 {
		return fmt.Errorf("saisis un entier positif ou nul")
	}
	return nil
}

func (m *Model) quantityForm(replace bool) tea.Cmd {
	quantity := "1"
	path := "/api/cart/items"
	method := "POST"
	product := m.detail.ID
	if replace {
		line := m.cart.Items[m.cursor]
		quantity = strconv.Itoa(line.Quantity)
		path += "/" + line.ID
		method = "PATCH"
	}
	return m.setForm(huh.NewForm(huh.NewGroup(huh.NewInput().Title("Quantité").Value(&quantity).Validate(positive))), func() tea.Cmd {
		n, _ := strconv.Atoi(quantity)
		body := map[string]any{"quantity": n}
		if !replace {
			body["product_id"] = product
		}
		return m.call("panier", method, path, body, &dto.Cart{})
	})
}

func (m *Model) searchForm() tea.Cmd {
	keys := []string{"name", "description", "category_id", "min_price_ht_cents", "max_price_ht_cents", "min_price_ttc_cents", "max_price_ttc_cents"}
	titles := []string{"Nom", "Description", "Catégorie", "HT minimum (centimes)", "HT maximum (centimes)", "TTC minimum (centimes)", "TTC maximum (centimes)"}
	values := make([]string, len(keys))
	fields := []huh.Field{}
	for i := range keys {
		if i == 2 {
			options := []huh.Option[string]{huh.NewOption("Toutes les catégories", "")}
			for _, category := range m.categories {
				options = append(options, huh.NewOption(category.Name, category.ID))
			}
			fields = append(fields, huh.NewSelect[string]().Key(keys[i]).Title(titles[i]).Options(options...).Value(&values[i]))
			continue
		}
		input := huh.NewInput().Key(keys[i]).Title(titles[i]).Value(&values[i])
		if i >= 3 {
			input.Validate(func(s string) error {
				if s == "" {
					return nil
				}
				return nonNegative(s)
			})
		}
		fields = append(fields, input)
	}
	return m.setForm(huh.NewForm(huh.NewGroup(fields...)), func() tea.Cmd {
		q := url.Values{}
		for i, key := range keys {
			if values[i] != "" {
				q.Set(key, values[i])
			}
		}
		m.filter = "?" + q.Encode()
		return m.loadCatalogue()
	})
}

func (m *Model) productForm() tea.Cmd {
	if len(m.categories) == 0 {
		m.status = "Aucune catégorie. Applique la migration 006_seed_categories.sql avant de créer un produit."
		return nil
	}
	var name, description, category string
	price, vat, stock := "0", "2000", "0"
	options := []huh.Option[string]{}
	for _, c := range m.categories {
		options = append(options, huh.NewOption(c.Name, c.ID))
	}
	return m.setForm(huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Nom du produit").Value(&name).Validate(func(s string) error {
			if strings.TrimSpace(s) == "" {
				return fmt.Errorf("nom requis")
			}
			return nil
		}),
		huh.NewInput().Title("Description").Value(&description),
		huh.NewSelect[string]().Title("Catégorie").Options(options...).Value(&category),
		huh.NewInput().Title("Prix HT (centimes : 5000 = 50 €)").Value(&price).Validate(nonNegative),
		huh.NewInput().Title("TVA (points de base : 2000 = 20 %)").Value(&vat).Validate(nonNegative),
		huh.NewInput().Title("Stock").Value(&stock).Validate(nonNegative),
	)), func() tea.Cmd {
		p, _ := strconv.ParseInt(price, 10, 64)
		v, ve := strconv.ParseInt(vat, 10, 32)
		s, se := strconv.ParseInt(stock, 10, 32)
		if ve != nil || se != nil {
			return func() tea.Msg { return result{err: fmt.Errorf("TVA ou stock hors capacité")} }
		}
		body := dto.CreateProduct{Name: name, Description: &description, CategoryID: category, PriceHTCents: &p, VATRateBasisPoints: ptr(int(v)), Stock: ptr(int(s))}
		return m.call("created", "POST", "/api/admin/products", body, &dto.Product{})
	})
}

func ptr[T any](value T) *T { return &value }

func (m *Model) clearSession() {
	m.api = m.api.WithToken("")
	m.cart, m.detail = dto.Cart{}, dto.Product{}
	m.products, m.categories, m.users = nil, nil, nil
	m.selectedUser = dto.User{}
	m.orders, m.form, m.submit = nil, nil, nil
	m.userID, m.email, m.pendingEmail, m.filter, m.status = "", "", "", "", ""
	m.ownsToken, m.busy, m.cursor, m.page = false, false, 0, "accueil"
}
