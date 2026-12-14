// Package theme exposes the lipgloss color palette used across the TUI.
package theme

import "github.com/charmbracelet/lipgloss"

var (
	Yellow    = lipgloss.AdaptiveColor{Dark: "#FFFF00", Light: "#665500"}
	YellowDim = lipgloss.AdaptiveColor{Dark: "#B3B39A", Light: "#505050"}
	YellowSel = lipgloss.AdaptiveColor{Dark: "#1E1E00", Light: "#FFF4BB"}
	Red       = lipgloss.AdaptiveColor{Dark: "#FF8585", Light: "#A61919"}
)

// Border returns the standard rounded border in the focused/unfocused color.
func Border(focused bool) lipgloss.Style {
	c := YellowDim
	if focused {
		c = Yellow
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(c)
}

// Text returns a baseline yellow text style.
func Text() lipgloss.Style { return lipgloss.NewStyle().Foreground(Yellow) }

// Dim returns a dim text style.
func Dim() lipgloss.Style { return lipgloss.NewStyle().Foreground(YellowDim) }

// Error returns a red text style.
func Error() lipgloss.Style { return lipgloss.NewStyle().Foreground(Red) }
