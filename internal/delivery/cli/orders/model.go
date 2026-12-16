package orders

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

type Model struct {
	api           apiClient
	admin         bool
	email         string
	title         string
	notice        string
	form          *huh.Form
	submit        func(*huh.Form) tea.Cmd
	page          viewport.Model
	hint          string
	action        func() tea.Cmd
	loading       bool
	width, height int
	back          func() tea.Cmd
	sharedSession bool
	ctx           context.Context
}

func NewClient() *Model { return newModel(false) }

func newModel(admin bool) *Model {
	m := &Model{api: newClient(), admin: admin, page: viewport.New(), ctx: context.Background()}
	m.page.SoftWrap = true
	m.resize(80, 24)
	return m
}

func (m *Model) Init() tea.Cmd {
	if m.api.token != "" {
		return m.home()
	}
	return m.login()
}

// NewSession reuses an authenticated catalogue session without a second login.
func NewSession(ctx context.Context, baseURL, token, email string, admin bool, back func() tea.Cmd) *Model {
	m := newModel(admin)
	m.api.base = strings.TrimRight(baseURL, "/") + "/api"
	m.api.token = token
	m.email, m.back, m.sharedSession = email, back, true
	m.ctx = ctx
	return m
}

// Payment opens the existing checkout preview for an authenticated session.
func (m *Model) Payment() tea.Cmd { return m.preview() }

func (m *Model) Close() error {
	if m.api.token == "" || m.sharedSession {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := m.api.request(ctx, "POST", "/auth/logout", nil, nil)
	m.api.token = ""
	return err
}

func (m *Model) resize(w, h int) {
	if w < 1 || h < 1 {
		return
	}
	m.width = max(25, min(90, w-4))
	m.height = max(5, h-10)
	m.page.SetWidth(m.width)
	m.page.SetHeight(m.height)
	if m.form != nil {
		m.form.WithWidth(m.width).WithHeight(m.height)
	}
}

type response func() tea.Cmd

func request[T any](m *Model, method, path string, body any, success func(T) tea.Cmd) tea.Cmd {
	m.loading = true
	m.notice = ""
	client := m.api
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return func() tea.Msg {
		var value T
		var result any = &value
		if method == "PATCH" {
			result = nil
		}
		err := client.request(ctx, method, path, body, result)
		return response(func() tea.Cmd {
			m.loading = false
			if err != nil {
				m.notice = clean(err.Error())
				return m.home()
			}
			return success(value)
		})
	}
}

func (m *Model) showForm(title string, submit func(*huh.Form) tea.Cmd, fields ...huh.Field) tea.Cmd {
	m.title = title
	m.action = nil
	m.hint = ""
	m.submit = submit
	m.form = huh.NewForm(huh.NewGroup(fields...)).WithWidth(m.width).WithHeight(m.height)
	return m.form.Init()
}

func (m *Model) showPage(title, content, hint string, action func() tea.Cmd) tea.Cmd {
	m.form = nil
	m.submit = nil
	m.title = title
	m.hint = hint
	m.action = action
	m.page.SetContent(content)
	m.page.GotoTop()
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch event := msg.(type) {
	case response:
		return m, event()
	case tea.WindowSizeMsg:
		m.resize(event.Width, event.Height)
		return m, nil
	case tea.KeyPressMsg:
		if event.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.loading {
			return m, nil
		}
		if event.String() == "esc" {
			if m.api.token == "" {
				return m, tea.Quit
			}
			m.notice = ""
			return m, m.home()
		}
		if event.String() == "enter" && m.action != nil {
			return m, m.action()
		}
	}
	if m.loading {
		return m, nil
	}
	if m.form != nil {
		_, cmd := m.form.Update(msg)
		if m.form.State == huh.StateCompleted {
			f, submit := m.form, m.submit
			m.form, m.submit = nil, nil
			return m, submit(f)
		}
		return m, cmd
	}
	var cmd tea.Cmd
	m.page, cmd = m.page.Update(msg)
	return m, cmd
}

func color(hex string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)) }

func (m *Model) View() tea.View {
	label := "ESPACE CLIENT"
	if m.admin {
		label = "ADMINISTRATION"
	}
	brand := lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("#8CEAD3")).Foreground(lipgloss.Color("#112C33")).Padding(0, 1).Render(label)
	header := brand + "  " + color("#94A3B8").Render(clean(m.email))
	title := color("#8CEAD3").Bold(true).Render(m.title)
	body := m.page.View()
	if m.form != nil {
		body = m.form.View()
	}
	if m.loading {
		body = "Chargement…"
	}
	if m.notice != "" {
		body = color("#F6BD60").Render(m.notice) + "\n" + body
	}
	help := m.hint + "Échap · retour   Ctrl+C · quitter"
	view := tea.NewView(lipgloss.NewStyle().Padding(1, 2).Width(m.width + 4).Render(
		header + "\n\n" + title + "\n\n" + body + "\n" + color("#94A3B8").Render(help)))
	view.AltScreen = true
	return view
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

func money(cents int64) string { return fmt.Sprintf("%d,%02d €", cents/100, cents%100) }
