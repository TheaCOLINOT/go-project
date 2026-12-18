package ssh

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	gossh "golang.org/x/crypto/ssh"
)

type terminalBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *terminalBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}
func (b *terminalBuffer) text() string { b.mu.Lock(); defer b.mu.Unlock(); return b.buffer.String() }

func waitText(t *testing.T, b *terminalBuffer, value string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(b.text(), value) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("terminal missing %q: %s", value, b.text())
}

func TestSSHClientSessions(t *testing.T) {
	logout := make(chan string, 10)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/login":
			var credentials struct{ Email, Password string }
			json.NewDecoder(r.Body).Decode(&credentials)
			if credentials.Password != "correct" {
				w.WriteHeader(401)
				io.WriteString(w, `{"error":"invalid credentials"}`)
				return
			}
			json.NewEncoder(w).Encode(map[string]string{"access_token": credentials.Email})
		case "/api/products":
			io.WriteString(w, `{"items":[{"id":"id","name":"Clavier","price_ttc_cents":6000,"stock":10}]}`)
		case "/api/cart":
			name := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			json.NewEncoder(w).Encode(map[string]any{"items": []any{map[string]any{"id": "line", "name": name, "quantity": 1, "is_active": true, "stock": 10, "subtotal_ttc_cents": 6000}}, "total_ttc_cents": 6000})
		case "/api/auth/logout":
			logout <- r.Header.Get("Authorization")
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer backend.Close()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := gossh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	server, err := NewClientServer(backend.URL, signer)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(listener) }()
	defer func() { server.Close(); <-serveDone }()
	dial := func(user, password string) (*gossh.Client, error) {
		return gossh.Dial("tcp", listener.Addr().String(), &gossh.ClientConfig{User: user, Auth: []gossh.AuthMethod{gossh.Password(password)}, HostKeyCallback: gossh.FixedHostKey(signer.PublicKey()), Timeout: 5 * time.Second})
	}
	if rejected, err := dial("alice", "wrong"); err == nil {
		rejected.Close()
		t.Fatal("wrong password accepted")
	}
	var sessions []*gossh.Session
	var clients []*gossh.Client
	var inputs []io.WriteCloser
	var buffers []*terminalBuffer
	for _, user := range []string{"alice", "bob"} {
		connection, err := dial(user, "correct")
		if err != nil {
			t.Fatal(err)
		}
		clients = append(clients, connection)
		defer connection.Close()
		session, err := connection.NewSession()
		if err != nil {
			t.Fatal(err)
		}
		sessions = append(sessions, session)
		defer session.Close()
		buffer := &terminalBuffer{}
		session.Stdout = buffer
		session.Stderr = buffer
		buffers = append(buffers, buffer)
		input, err := session.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		inputs = append(inputs, input)
		if err := session.RequestPty("xterm-256color", 24, 80, gossh.TerminalModes{}); err != nil {
			t.Fatal(err)
		}
		if err := session.Shell(); err != nil {
			t.Fatal(err)
		}
		for resize := 0; resize < 40; resize++ {
			if err := session.WindowChange(24+resize%5, 80+resize%10); err != nil {
				t.Fatal(err)
			}
		}
		waitText(t, buffer, "Clavier")
	}
	for i, user := range []string{"alice", "bob"} {
		if err := sessions[i].WindowChange(30, 100); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(inputs[i], "b"); err != nil {
			t.Fatal(err)
		}
		waitText(t, buffers[i], user)
		other := "alice"
		if user == "alice" {
			other = "bob"
		}
		if strings.Contains(buffers[i].text(), other) {
			t.Fatal("session data leaked")
		}
	}
	// Raw exec is rejected and cannot become an OS shell.
	extra, err := clients[0].NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := extra.Start("echo should-not-run"); err == nil {
		extra.Close()
		t.Fatal("exec accepted")
	}
	extra.Close()
	for i, session := range sessions {
		io.WriteString(inputs[i], "q")
		done := make(chan error, 1)
		go func() { done <- session.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("SSH UI did not exit")
		}
	}
	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case value := <-logout:
			seen[value] = true
		case <-time.After(5 * time.Second):
			t.Fatal("tokens not revoked")
		}
	}
	for _, user := range []string{"alice", "bob"} {
		if !seen[fmt.Sprintf("Bearer %s", user)] {
			t.Fatal("wrong session token revoked")
		}
	}
}
