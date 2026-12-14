package main

import (
	"log"

	tea "charm.land/bubbletea/v2"
	"github.com/TheaCOLINOT/go-project/internal/delivery/cli/orders"
)

func main() {
	model := orders.NewClient()
	_, err := tea.NewProgram(model).Run()
	if closeErr := model.Close(); closeErr != nil {
		log.Print(closeErr)
	}
	if err != nil {
		log.Fatal(err)
	}
}
