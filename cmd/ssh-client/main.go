package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	charmssh "charm.land/ssh"
	deliveryssh "github.com/TheaCOLINOT/go-project/internal/delivery/ssh"
	gossh "golang.org/x/crypto/ssh"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	keyPath := os.Getenv("SSH_HOST_KEY")
	if keyPath == "" {
		keyPath = ".ssh/host_ed25519"
	}
	key, err := os.ReadFile(keyPath)
	if err != nil {
		return errors.New("clé d’hôte SSH absente : définir SSH_HOST_KEY (voir docs/produits-panier.md)")
	}
	signer, err := gossh.ParsePrivateKey(key)
	if err != nil {
		return errors.New("clé d’hôte SSH invalide ou chiffrée")
	}
	baseURL := os.Getenv("API_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}
	server, err := deliveryssh.NewClientServer(baseURL, signer)
	if err != nil {
		return err
	}
	server.Addr = os.Getenv("SSH_ADDR")
	if server.Addr == "" {
		server.Addr = "127.0.0.1:2222"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if server.Shutdown(shutdown) != nil {
			server.Close()
		}
	}()
	log.Printf("SSH client listening on %s", server.Addr)
	err = server.ListenAndServe()
	if errors.Is(err, charmssh.ErrServerClosed) {
		return nil
	}
	return err
}
