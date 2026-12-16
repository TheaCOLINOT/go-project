package ssh

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"testing"
	"time"

	gossh "golang.org/x/crypto/ssh"
)

func newKey(t *testing.T) gossh.Signer {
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

func TestAdminSession(t *testing.T) {
	host, authorized := newKey(t), newKey(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	server, err := NewAdminServer("http://localhost:8080", host, authorized.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	go server.Serve(listener)
	defer server.Close()

	dial := func(key gossh.Signer) (*gossh.Client, error) {
		return gossh.Dial("tcp", address, &gossh.ClientConfig{
			User: "admin", Auth: []gossh.AuthMethod{gossh.PublicKeys(key)},
			HostKeyCallback: gossh.FixedHostKey(host.PublicKey()), Timeout: 5 * time.Second,
		})
	}
	if c, err := dial(newKey(t)); err == nil {
		c.Close()
		t.Fatal("clé inconnue acceptée")
	}
	client, err := dial(authorized)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	t.Run("redimensionnement", func(t *testing.T) { checkScreen(t, client, 25, 90) })
	t.Run("dimensions inconnues", func(t *testing.T) { checkScreen(t, client, 0, 0) })
}

func checkScreen(t *testing.T, client *gossh.Client, rows, columns int) {
	t.Helper()
	session, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	out, err := session.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := session.RequestPty("xterm-256color", rows, columns, gossh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}
	if err := session.Shell(); err != nil {
		t.Fatal(err)
	}
	if rows > 0 {
		if err := session.WindowChange(30, 100); err != nil {
			t.Fatal(err)
		}
	}
	ready := make(chan error, 1)
	go func() {
		var output bytes.Buffer
		buf := make([]byte, 1024)
		for {
			n, err := out.Read(buf)
			output.Write(buf[:n])
			if bytes.Contains(output.Bytes(), []byte("Connexion")) {
				ready <- nil
				return
			}
			if err != nil || output.Len() > 65536 {
				ready <- io.ErrUnexpectedEOF
				return
			}
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("écran de connexion absent")
	}
}
