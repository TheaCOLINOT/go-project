package main

import (
	"log"
	"os"

	"github.com/TheaCOLINOT/go-project/internal/delivery/ssh"
	gossh "golang.org/x/crypto/ssh"
)

func main() {
	addr := os.Getenv("SSH_ADMIN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:2223"
	}
	host, err := gossh.ParsePrivateKey(keyFile("SSH_HOST_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	key, _, _, _, err := gossh.ParseAuthorizedKey(keyFile("SSH_ADMIN_PUBLIC_KEY"))
	if err != nil {
		log.Fatal(err)
	}
	baseURL := os.Getenv("API_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080"
	}
	server, err := ssh.NewAdminServer(baseURL, host, key)
	if err != nil {
		log.Fatal(err)
	}
	server.Addr = addr
	log.Printf("Administration SSH sur %s", addr)
	log.Fatal(server.ListenAndServe())
}

func keyFile(name string) []byte {
	path := os.Getenv(name)
	if path == "" {
		log.Fatalf("Définissez %s avec le chemin du fichier de clé", name)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return data
}
