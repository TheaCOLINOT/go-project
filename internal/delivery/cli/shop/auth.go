package shop

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
)

func (m *Model) welcomeForm() tea.Cmd {
	m.page = "accueil"
	var action string
	choices := []huh.Option[string]{huh.NewOption("Se connecter", "login")}
	if !m.admin {
		choices = append(choices, huh.NewOption("Créer un compte", "register"))
	}
	choices = append(choices, huh.NewOption("Confirmer mon compte", "confirm"), huh.NewOption("Renvoyer le code de confirmation", "resend"), huh.NewOption("Mot de passe oublié", "forgot"), huh.NewOption("J’ai un code de réinitialisation", "reset"), huh.NewOption("Quitter", "quit"))
	return m.setForm(huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Key("action").Title("Bienvenue").Options(choices...).Value(&action))), func() tea.Cmd {
		m.busy = false
		m.status = ""
		switch action {
		case "login":
			m.loginForm()
			return m.form.Init()
		case "register":
			return m.registerForm()
		case "confirm":
			return m.confirmForm("")
		case "resend":
			return m.emailForm("Renvoyer le code", "/api/auth/resend-confirmation", "resent")
		case "forgot":
			return m.emailForm("Mot de passe oublié", "/api/auth/forgot-password", "forgot")
		case "reset":
			return m.resetForm("")
		default:
			return tea.Quit
		}
	})
}

func passwordInput(value string) error {
	if len(value) < 8 || len(value) > 256 {
		return fmt.Errorf("8 à 256 octets requis")
	}
	return nil
}

func (m *Model) registerForm() tea.Cmd {
	m.page = "inscription"
	var email, password, confirmation string
	return m.setForm(huh.NewForm(huh.NewGroup(
		huh.NewInput().Key("email").Title("Adresse e-mail").Value(&email),
		huh.NewInput().Key("password").Title("Mot de passe").EchoMode(huh.EchoModePassword).Value(&password).Validate(passwordInput),
		huh.NewInput().Key("repeat").Title("Confirmer le mot de passe").EchoMode(huh.EchoModePassword).Value(&confirmation).Validate(func(s string) error {
			if s != password {
				return fmt.Errorf("les mots de passe diffèrent")
			}
			return nil
		}),
	)), func() tea.Cmd {
		m.pendingEmail = strings.TrimSpace(email)
		body := map[string]string{"email": m.pendingEmail, "password": password}
		password = ""
		confirmation = ""
		return m.call("registered", "POST", "/api/auth/register", body, &dto.User{})
	})
}

func codeInput(value string) error {
	if len(value) != 6 {
		return fmt.Errorf("code à 6 chiffres requis")
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return fmt.Errorf("code à 6 chiffres requis")
		}
	}
	return nil
}

func (m *Model) confirmForm(email string) tea.Cmd {
	m.page = "confirmation"
	var code string
	return m.setForm(huh.NewForm(huh.NewGroup(huh.NewInput().Key("email").Title("Adresse e-mail").Value(&email), huh.NewInput().Key("code").Title("Code de confirmation reçu par e-mail").Value(&code).Validate(codeInput))), func() tea.Cmd {
		return m.call("confirmed", "POST", "/api/auth/confirm", map[string]string{"email": strings.TrimSpace(email), "code": code}, &dto.User{})
	})
}

func (m *Model) emailForm(title, path, kind string) tea.Cmd {
	m.page = title
	var email string
	return m.setForm(huh.NewForm(huh.NewGroup(huh.NewInput().Key("email").Title(title+" · adresse e-mail").Value(&email))), func() tea.Cmd {
		m.pendingEmail = strings.TrimSpace(email)
		return m.call(kind, "POST", path, map[string]string{"email": m.pendingEmail}, nil)
	})
}

func (m *Model) resetForm(email string) tea.Cmd {
	m.page = "réinitialisation"
	var code, password, confirmation string
	return m.setForm(huh.NewForm(huh.NewGroup(
		huh.NewInput().Key("email").Title("Adresse e-mail").Value(&email),
		huh.NewInput().Key("code").Title("Code de réinitialisation reçu par e-mail").Value(&code).Validate(codeInput),
		huh.NewInput().Key("password").Title("Nouveau mot de passe").EchoMode(huh.EchoModePassword).Value(&password).Validate(passwordInput),
		huh.NewInput().Key("repeat").Title("Confirmer le mot de passe").EchoMode(huh.EchoModePassword).Value(&confirmation).Validate(func(s string) error {
			if s != password {
				return fmt.Errorf("les mots de passe diffèrent")
			}
			return nil
		}),
	)), func() tea.Cmd {
		body := map[string]string{"email": strings.TrimSpace(email), "code": code, "new_password": password}
		password = ""
		confirmation = ""
		return m.call("reset", "POST", "/api/auth/reset-password", body, &dto.User{})
	})
}
