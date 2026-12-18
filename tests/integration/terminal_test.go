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

	"charm.land/ssh"
	applicationcart "github.com/TheaCOLINOT/go-project/internal/application/cart"
	applicationorder "github.com/TheaCOLINOT/go-project/internal/application/order"
	applicationuser "github.com/TheaCOLINOT/go-project/internal/application/user"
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

func terminalKey(t *testing.T) gossh.Signer {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := gossh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

type terminal struct {
	t       *testing.T
	session *gossh.Session
	input   io.Writer
	output  *screen
	offset  int
}

func openTerminal(t *testing.T, server *ssh.Server, login string, auth gossh.AuthMethod) *terminal {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	t.Cleanup(func() { server.Close(); <-done })
	connection, err := gossh.Dial("tcp", listener.Addr().String(), &gossh.ClientConfig{
		User:            login,
		Auth:            []gossh.AuthMethod{auth},
		HostKeyCallback: gossh.FixedHostKey(server.HostSigners[0].PublicKey()),
		Timeout:         5 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	session, err := connection.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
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
	return &terminal{t: t, session: session, input: input, output: output}
}

func (term *terminal) wait(value string) {
	term.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		text := term.output.text()
		if i := strings.Index(text[term.offset:], value); i >= 0 {
			term.offset += i + len(value)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	term.t.Fatalf("texte absent du terminal : %q\n%s", value, term.output.text()[term.offset:])
}

func (term *terminal) send(value string) {
	term.t.Helper()
	if _, err := io.WriteString(term.input, value); err != nil {
		term.t.Fatal(err)
	}
}

func (term *terminal) quit() {
	term.t.Helper()
	term.send("\x03")
	finished := make(chan error, 1)
	go func() { finished <- term.session.Wait() }()
	select {
	case err := <-finished:
		if err != nil {
			term.t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		term.t.Fatal("la session SSH ne se ferme pas")
	}
}

func TestTerminalCartOverSSH(t *testing.T) {
	db := database(t)
	repo := postgres.NewCartRepository(db)
	h := router(db, delivery.WithCart(applicationcart.New(repo)))
	admin := account(t, h, db, "admin@example.com", "admin")
	account(t, h, db, "terminal@example.com", "customer")
	createProduct(t, h, admin, "Clavier terminal", 5000, 2000, 10)
	backend := httptest.NewServer(h)
	t.Cleanup(backend.Close)
	server, err := deliveryssh.NewClientServer(backend.URL, terminalKey(t))
	if err != nil {
		t.Fatal(err)
	}
	term := openTerminal(t, server, "terminal@example.com", gossh.Password("integration-password"))
	wait, send := term.wait, term.send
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
	term.quit()
}

func TestAdminProductsAndOrdersOverSSH(t *testing.T) {
	db := database(t)
	orders := applicationorder.NewAdmin(postgres.NewOrderRepository(db))
	users := applicationuser.New(postgres.NewUserRepository(db))
	h := router(db, delivery.AdminOrderRoutes(orders, users), delivery.UserAdminRoutes(applicationuser.NewAdmin(postgres.NewUserRepository(db), hasher{}.Hash)))
	token := account(t, h, db, "admin@example.com", "admin")
	request(t, h, "POST", "/api/auth/logout", token, "", 204)
	backend := httptest.NewServer(h)
	t.Cleanup(backend.Close)
	key := terminalKey(t)
	server, err := deliveryssh.NewAdminServer(backend.URL, terminalKey(t), key.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	term := openTerminal(t, server, "admin", gossh.PublicKeys(key))
	term.wait("Bienvenue")
	term.send("\r")
	term.wait("Adresse e-mail")
	term.send("admin@example.com\r")
	term.wait("shift+tab")
	term.send("integration-password\r")
	term.wait("créer un produit")
	term.send("n")
	term.wait("Nom du produit")
	term.send("Stylo bleu\r")
	term.wait("shift+tab")
	term.send("Encre bleue\r")
	term.wait("filter")
	term.send("\r")
	term.wait("enter next")
	term.send("\x01\x0b500\r")
	term.wait("2000")
	term.send("\r")
	term.wait("submit")
	term.send("\x01\x0b10\r")
	term.wait("Stylo bleu · 6,00")
	term.send("u")
	term.wait("Créer un utilisateur")
	term.wait("admin@example.com")
	term.send("\x1b")
	term.wait("créer un produit")
	term.send("o")
	term.wait("Toutes les commandes")
	term.send("\r")
	term.wait("Aucune commande")
	term.quit()
	var active int
	if err := db.QueryRow("SELECT count(*) FROM auth_tokens WHERE purpose='access' AND used_at IS NULL").Scan(&active); err != nil || active != 0 {
		t.Fatalf("sessions encore actives après déconnexion : %d (%v)", active, err)
	}
}
