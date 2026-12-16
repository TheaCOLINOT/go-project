package main

import (
	"context"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/client"
	tea "github.com/charmbracelet/bubbletea"
	"log"
	"os"
)

func main() {
	base := os.Getenv("API_URL")
	if base == "" {
		base = "http://localhost:8080"
	}
	c, err := api.New(base, os.Getenv("API_TOKEN"))
	if err != nil {
		log.Fatal(err)
	}
	if _, err := tea.NewProgram(client.New(context.Background(), c), tea.WithAltScreen()).Run(); err != nil {
		log.Fatal(err)
	}
}
