package ssh

import (
	"context"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	charmssh "charm.land/ssh"
	gossh "golang.org/x/crypto/ssh"

	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/client"
)

type sessionKey struct{}
type clientTerminal struct {
	pty    charmssh.Pty
	resize <-chan charmssh.Window
}
type sessionState struct {
	api     *api.Client
	used    atomic.Bool
	cleanup sync.Once
}

func (s *sessionState) close() {
	s.cleanup.Do(func() {
		if s.api.Token == "" {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.api.Do(ctx, "POST", "/api/auth/logout", nil, nil)
	})
}

// NewClientServer opens the shared client interface over SSH.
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
	// The public entry point opens the application menu without an API session.
	server.KeyboardInteractiveHandler = func(ctx charmssh.Context, _ gossh.KeyboardInteractiveChallenge) bool {
		if ctx.User() != "boutique" {
			return false
		}
		ctx.SetValue(sessionKey{}, &sessionState{api: base.WithToken("")})
		return true
	}
	var pending sync.Map
	server.SessionRequestCallback = func(session charmssh.Session, kind string) bool {
		// Capture the PTY in the request loop, before the session handler runs.
		pty, resize, ok := session.Pty()
		if kind != "shell" || !ok {
			return false
		}
		pending.Store(session, clientTerminal{pty: pty, resize: resize})
		return true
	}
	server.Handler = func(session charmssh.Session) {
		captured, ok := pending.LoadAndDelete(session)
		if !ok {
			io.WriteString(session, "Un terminal est requis : utiliser ssh -t.\r\n")
			session.Exit(1)
			return
		}
		state, ok := session.Context().Value(sessionKey{}).(*sessionState)
		if !ok || !state.used.CompareAndSwap(false, true) {
			io.WriteString(session, "Une seule interface par connexion SSH est autorisée.\r\n")
			session.Exit(1)
			return
		}
		defer state.close()
		terminal := captured.(clientTerminal)
		pty, resize := terminal.pty, terminal.resize
		if pty.Window.Width <= 0 || pty.Window.Height <= 0 {
			pty.Window.Width, pty.Window.Height = 80, 24
		}
		model := client.New(session.Context(), state.api)
		model.DisableLogin = state.api.Token != ""
		defer model.Close()
		program := tea.NewProgram(model, tea.WithContext(session.Context()), tea.WithInput(session), tea.WithOutput(session), tea.WithEnvironment([]string{"TERM=" + pty.Term}), tea.WithoutSignalHandler(), tea.WithWindowSize(pty.Window.Width, pty.Window.Height))
		done := make(chan struct{})
		defer close(done)
		go func() {
			for {
				select {
				case window, open := <-resize:
					if !open {
						return
					}
					if window.Width > 0 && window.Height > 0 {
						program.Send(tea.WindowSizeMsg{Width: window.Width, Height: window.Height})
					}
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
