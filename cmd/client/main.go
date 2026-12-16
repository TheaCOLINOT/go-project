package main

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/api"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/client"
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
	model := client.New(context.Background(), c)
	_, err = tea.NewProgram(model).Run()
	if closeErr := model.Close(); closeErr != nil {
		log.Print(closeErr)
	}
	if err != nil {
		log.Fatal(err)
	}
}
