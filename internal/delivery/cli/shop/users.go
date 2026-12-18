package shop

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/http/dto"
)

func (m *Model) loadUsers() tea.Cmd {
	m.busy = true
	return tea.Batch(m.spinner.Tick, m.call("users", "GET", "/api/admin/users", nil, &[]dto.User{}))
}
func roleOptions() []huh.Option[string] {
	return []huh.Option[string]{huh.NewOption("Client", "customer"), huh.NewOption("Administrateur", "admin")}
}

func (m *Model) usersForm() tea.Cmd {
	m.page = "utilisateurs"
	var action string
	options := []huh.Option[string]{huh.NewOption("Créer un utilisateur", "new"), huh.NewOption("Retour au catalogue", "back")}
	for _, u := range m.users {
		state := "non confirmé"
		if u.IsConfirmed {
			state = "confirmé"
		}
		options = append(options, huh.NewOption(fmt.Sprintf("%s · %s · %s", u.Email, u.Role, state), u.ID))
	}
	return m.setForm(huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Key("user").Title("Utilisateurs").Options(options...).Value(&action))), func() tea.Cmd {
		m.busy = false
		switch action {
		case "new":
			return m.createUserForm()
		case "back":
			return m.loadCatalogue()
		default:
			m.busy = true
			return m.call("userDetail", "GET", "/api/admin/users/"+action, nil, &dto.User{})
		}
	})
}

func (m *Model) createUserForm() tea.Cmd {
	var email, password, role string
	confirmed := false
	return m.setForm(huh.NewForm(huh.NewGroup(
		huh.NewInput().Key("email").Title("Adresse e-mail").Value(&email),
		huh.NewInput().Key("password").Title("Mot de passe initial").Value(&password).EchoMode(huh.EchoModePassword).Validate(passwordInput),
		huh.NewSelect[string]().Key("role").Title("Rôle").Options(roleOptions()...).Value(&role),
		huh.NewConfirm().Key("confirmed").Title("Confirmer ce compte ?").Value(&confirmed),
	)), func() tea.Cmd {
		body := map[string]any{"email": strings.TrimSpace(email), "password": password, "role": role, "is_confirmed": confirmed}
		password = ""
		return m.call("userSaved", "POST", "/api/admin/users", body, &dto.User{})
	})
}

func (m *Model) userActions() tea.Cmd {
	var action string
	u := m.selectedUser
	return m.setForm(huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Key("action").Title(fmt.Sprintf("%s · %s · confirmé : %t", u.Email, u.Role, u.IsConfirmed)).Description(fmt.Sprintf("%s · %s", u.BusinessID, u.ID)).Options(
		huh.NewOption("Modifier", "edit"), huh.NewOption("Confirmer le compte", "confirm"), huh.NewOption("Supprimer le compte", "delete"), huh.NewOption("Retour à la liste", "back"),
	).Value(&action))), func() tea.Cmd {
		m.busy = false
		switch action {
		case "edit":
			return m.editUserForm()
		case "confirm":
			m.busy = true
			return m.call("userSaved", "POST", "/api/admin/users/"+u.ID+"/confirm", nil, &dto.User{})
		case "delete":
			return m.deleteUserForm()
		default:
			return m.loadUsers()
		}
	})
}

func (m *Model) editUserForm() tea.Cmd {
	u := m.selectedUser
	email, role, confirmed := u.Email, u.Role, u.IsConfirmed
	return m.setForm(huh.NewForm(huh.NewGroup(huh.NewInput().Key("email").Title("Adresse e-mail").Value(&email), huh.NewSelect[string]().Key("role").Title("Rôle").Options(roleOptions()...).Value(&role), huh.NewConfirm().Key("confirmed").Title("Compte confirmé").Value(&confirmed))), func() tea.Cmd {
		return m.call("userSaved", "PATCH", "/api/admin/users/"+u.ID, map[string]any{"email": strings.TrimSpace(email), "role": role, "is_confirmed": confirmed}, &dto.User{})
	})
}

func (m *Model) deleteUserForm() tea.Cmd {
	remove := false
	u := m.selectedUser
	return m.setForm(huh.NewForm(huh.NewGroup(huh.NewConfirm().Key("delete").Title("Supprimer "+u.Email+" ? Ses commandes seront conservées.").Value(&remove))), func() tea.Cmd {
		if !remove {
			m.busy = false
			return m.userActions()
		}
		return m.call("userDeleted", "DELETE", "/api/admin/users/"+u.ID, nil, nil)
	})
}
