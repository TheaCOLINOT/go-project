package integration

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	applicationcart "github.com/TheaCOLINOT/go-project/internal/application/cart"
	delivery "github.com/TheaCOLINOT/go-project/internal/delivery/http"
	deliveryssh "github.com/TheaCOLINOT/go-project/internal/delivery/ssh"
	"github.com/TheaCOLINOT/go-project/internal/infrastructure/persistence/postgres"
	gossh "golang.org/x/crypto/ssh"
)

type screen struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Write(p)
}
func (s *screen) text() string { s.mu.Lock(); defer s.mu.Unlock(); return s.data.String() }

func TestTerminalCartOverSSH(t *testing.T) {
	db := database(t)
	repo := postgres.NewCartRepository(db)
	h := router(db, delivery.WithCart(applicationcart.New(repo)))
	admin := account(t, h, db, "admin@example.com", "admin")
	account(t, h, db, "terminal@example.com", "customer")
	createProduct(t, h, admin, "Clavier terminal", 5000, 2000, 10)
	backend := httptest.NewServer(h)
	defer backend.Close()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := gossh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	server, err := deliveryssh.NewClientServer(backend.URL, signer)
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
	connection, err := gossh.Dial("tcp", listener.Addr().String(), &gossh.ClientConfig{User: "terminal@example.com", Auth: []gossh.AuthMethod{gossh.Password("integration-password")}, HostKeyCallback: gossh.FixedHostKey(signer.PublicKey()), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	session, err := connection.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	output := &screen{}
	session.Stdout = output
	session.Stderr = output
	input, err := session.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.RequestPty("xterm-256color", 30, 120, gossh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	offset := 0
	wait := func(value string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			text := output.text()
			if i := strings.Index(text[offset:], value); i >= 0 {
				offset += i + len(value)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("terminal missing %q: %s", value, output.text())
	}
	send := func(value string) {
		t.Helper()
		if _, err := io.WriteString(input, value); err != nil {
			t.Fatal(err)
		}
	}
	wait("Clavier terminal")
	send("\r")
	wait("HT :")
	send("a")
	wait("Quantité")
	send("\x01\x0b2\r")
	wait("120,00")
	var owner string
	if err := db.QueryRow(`SELECT id FROM users WHERE email='terminal@example.com'`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	checkCart := func(quantity int, total int64) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		for {
			cart, err := repo.Get(ctx, owner)
			if err != nil {
				t.Fatal(err)
			}
			if len(cart.Items) == 1 && cart.Items[0].Quantity == quantity {
				if cart.TotalTTCCents != total {
					t.Fatalf("total TTC de %d centimes, attendu %d", cart.TotalTTCCents, total)
				}
				return
			}
			select {
			case <-ctx.Done():
				t.Fatalf("quantité attendue %d, panier reçu %+v", quantity, cart)
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	checkCart(2, 12000)
	send("m")
	wait("Quantité")
	send("\x01\x0b3\r")
	checkCart(3, 18000)
	send("d")
	wait("Aucun article.")
	v, err := repo.Get(t.Context(), owner)
	if err != nil || len(v.Items) != 0 || v.TotalTTCCents != 0 {
		t.Fatalf("TUI deletion not persisted: %+v %v", v, err)
	}
	send("q")
	finished := make(chan error, 1)
	go func() { finished <- session.Wait() }()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("terminal did not exit")
	}
}
