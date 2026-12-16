package styles

import (
	"fmt"
	"github.com/charmbracelet/lipgloss"
)

var (
	Title    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	Selected = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("120"))
	Muted    = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	Failure  = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
)

// Money formats integer cents without losing precision.
func Money(cents int64) string { return fmt.Sprintf("%d,%02d €", cents/100, cents%100) }
