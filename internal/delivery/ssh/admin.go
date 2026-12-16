package ssh

import (
	"bytes"
	"context"
	"fmt"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/ssh"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/orders"
	gossh "golang.org/x/crypto/ssh"
)

func NewAdminServer(address string, host gossh.Signer, authorized gossh.PublicKey) *ssh.Server {
	var pending sync.Map
	return &ssh.Server{
		Addr:        address,
		HostSigners: []ssh.Signer{host},
		PublicKeyHandler: func(ctx ssh.Context, key ssh.PublicKey) bool {
			return ctx.User() == "admin" && bytes.Equal(authorized.Marshal(), key.Marshal())
		},
		HandshakeTimeout: 10 * time.Second,
		IdleTimeout:      15 * time.Minute,
		SessionRequestCallback: func(s ssh.Session, kind string) bool {
			terminal, windows, ok := s.Pty()
			if kind != "shell" || !ok {
				return false
			}
			pending.Store(s, func() { runAdmin(s, terminal, windows) })
			return true
		},
		Handler: func(s ssh.Session) {
			if start, ok := pending.LoadAndDelete(s); ok {
				start.(func())()
			}
		},
	}
}

func runAdmin(s ssh.Session, terminal ssh.Pty, windows <-chan ssh.Window) {
	ctx, cancel := context.WithCancel(s.Context())
	defer cancel()
	model := orders.NewAdmin()
	if terminal.Window.Width <= 0 || terminal.Window.Height <= 0 {
		terminal.Window.Width, terminal.Window.Height = 80, 24
	}
	p := tea.NewProgram(model, tea.WithContext(ctx), tea.WithInput(s), tea.WithOutput(s),
		tea.WithEnvironment([]string{"TERM=" + terminal.Term}), tea.WithoutSignalHandler(),
		tea.WithWindowSize(terminal.Window.Width, terminal.Window.Height))
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case size, ok := <-windows:
				if !ok {
					return
				}
				if size.Width > 0 && size.Height > 0 {
					p.Send(tea.WindowSizeMsg{Width: size.Width, Height: size.Height})
				}
			}
		}
	}()
	_, err := p.Run()
	closeErr := model.Close()
	if (err != nil || closeErr != nil) && ctx.Err() == nil {
		fmt.Fprintln(s, "Session interrompue.")
		_ = s.Exit(1)
	}
}
