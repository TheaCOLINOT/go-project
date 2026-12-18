package ssh

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	gossh "golang.org/x/crypto/ssh"
)

func TestSSHGuestAccountScreens(t *testing.T) {
	requests := make(chan string, 10)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.URL.Path
		if r.URL.Path != "/api/auth/forgot-password" || r.Header.Get("Authorization") != "" {
			t.Error("unexpected guest request", r.URL.Path)
		}
		w.WriteHeader(204)
	}))
	defer backend.Close()
	host := newKey(t)
	server, err := NewClientServer(backend.URL, host)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	defer func() { server.Close(); <-done }()
	dial := func(user string) (*gossh.Client, error) {
		return gossh.Dial("tcp", listener.Addr().String(), &gossh.ClientConfig{
			User: user, HostKeyCallback: gossh.FixedHostKey(host.PublicKey()), Timeout: 5 * time.Second,
			Auth: []gossh.AuthMethod{gossh.KeyboardInteractive(func(string, string, []string, []bool) ([]string, error) { return nil, nil })},
		})
	}
	if c, err := dial("unknown@example.com"); err == nil {
		c.Close()
		t.Fatal("public transport accepted another username")
	}
	for index, screen := range []string{"Adresse e-mail", "Confirmer le mot", "Code de confirmation", "Renvoyer le code", "Mot de passe oublié ·", "Code de réinitialisation"} {
		t.Run(screen, func(t *testing.T) {
			connection, err := dial("boutique")
			if err != nil {
				t.Fatal(err)
			}
			defer connection.Close()
			session, err := connection.NewSession()
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			buffer := &terminalBuffer{}
			session.Stdout, session.Stderr = buffer, buffer
			input, err := session.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := session.RequestPty("xterm-256color", 40, 120, gossh.TerminalModes{}); err != nil {
				t.Fatal(err)
			}
			if err := session.Shell(); err != nil {
				t.Fatal(err)
			}
			for n := 0; n < 40; n++ {
				if err := session.WindowChange(40+n%5, 120+n%10); err != nil {
					t.Fatal(err)
				}
			}
			waitText(t, buffer, "Bienvenue")
			for n := 0; n < index; n++ {
				io.WriteString(input, "\x1b[B")
			}
			io.WriteString(input, "\r")
			waitText(t, buffer, screen)
			if index == 4 {
				io.WriteString(input, "client@example.com\r")
				waitText(t, buffer, "Si le compte existe")
				select {
				case path := <-requests:
					if path != "/api/auth/forgot-password" {
						t.Fatal(path)
					}
				case <-time.After(time.Second):
					t.Fatal("reset request missing")
				}
			}
			io.WriteString(input, "\x03")
			wait := make(chan error, 1)
			go func() { wait <- session.Wait() }()
			select {
			case err := <-wait:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("guest session did not exit")
			}
		})
	}
	select {
	case path := <-requests:
		t.Fatal("unexpected API access before login", path)
	default:
	}
}
