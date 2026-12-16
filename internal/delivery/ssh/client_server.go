package ssh

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	charmssh "charm.land/ssh"
	tea "github.com/charmbracelet/bubbletea"
	gossh "golang.org/x/crypto/ssh"

	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/client"
)

type sessionKey struct{}
type sessionState struct {
	api     *api.Client
	used    atomic.Bool
	cleanup sync.Once
}

func (s *sessionState) close() {
	s.cleanup.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.api.Do(ctx, "POST", "/api/auth/logout", nil, nil)
	})
}

// NewClientServer bridges SSH authentication to P1's existing HTTP login.
// It exposes only the client TUI, never an operating-system shell.
func NewClientServer(baseURL string, signer charmssh.Signer) (*charmssh.Server, error) {
	base, err := api.New(baseURL, "")
	if err != nil {
		return nil, err
	}
	if signer == nil {
		return nil, fmt.Errorf("SSH host key is required")
	}
	server := &charmssh.Server{HostSigners: []charmssh.Signer{signer}, HandshakeTimeout: 10 * time.Second, IdleTimeout: 10 * time.Minute, MaxTimeout: time.Hour}
	server.ServerConfigCallback = func(charmssh.Context) *gossh.ServerConfig { return &gossh.ServerConfig{MaxAuthTries: 3} }
	server.PasswordHandler = func(ctx charmssh.Context, password string) bool {
		var response struct {
			Token string `json:"access_token"`
		}
		body := map[string]string{"email": ctx.User(), "password": password}
		if err := base.Do(ctx, "POST", "/api/auth/login", body, &response); err != nil || response.Token == "" {
			return false
		}
		state := &sessionState{api: base.WithToken(response.Token)}
		ctx.SetValue(sessionKey{}, state)
		go func() { <-ctx.Done(); state.close() }()
		return true
	}
	server.SessionRequestCallback = func(_ charmssh.Session, kind string) bool { return kind == "shell" }
	server.Handler = func(session charmssh.Session) {
		state, ok := session.Context().Value(sessionKey{}).(*sessionState)
		if !ok || !state.used.CompareAndSwap(false, true) {
			io.WriteString(session, "Une seule interface par connexion SSH est autorisée.\r\n")
			session.Exit(1)
			return
		}
		defer state.close()
		pty, resize, ok := session.Pty()
		if !ok {
			io.WriteString(session, "Un terminal est requis : utiliser ssh -t.\r\n")
			session.Exit(1)
			return
		}
		model := client.New(session.Context(), state.api)
		model.DisableLogin = true
		program := tea.NewProgram(model, tea.WithContext(session.Context()), tea.WithInput(session), tea.WithOutput(session), tea.WithEnvironment([]string{"TERM=" + pty.Term}), tea.WithAltScreen(), tea.WithoutSignalHandler())
		done := make(chan struct{})
		defer close(done)
		go func() {
			program.Send(tea.WindowSizeMsg{Width: pty.Window.Width, Height: pty.Window.Height})
			for {
				select {
				case window, open := <-resize:
					if !open {
						return
					}
					program.Send(tea.WindowSizeMsg{Width: window.Width, Height: window.Height})
				case <-done:
					return
				case <-session.Context().Done():
					return
				}
			}
		}()
		if _, err := program.Run(); err != nil && session.Context().Err() == nil {
			io.WriteString(session, "La session terminal s’est interrompue.\r\n")
			session.Exit(1)
			return
		}
		session.Exit(0)
	}
	return server, nil
}
