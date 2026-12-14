// Package theme exposes the lipgloss color palette used across the TUI.
package theme

import (
	"github.com/charmbracelet/lipgloss"
	"strings"
	"time"
)

var (
	MutedBorder = lipgloss.AdaptiveColor{Dark: "#65654A", Light: "#77775A"}
	Green       = lipgloss.AdaptiveColor{Dark: "#6EE7A0", Light: "#006032"}
	Amber       = lipgloss.AdaptiveColor{Dark: "#FFB454", Light: "#904100"}
	Violet      = lipgloss.AdaptiveColor{Dark: "#B9A0FF", Light: "#5738A0"}
	Blue        = lipgloss.AdaptiveColor{Dark: "#7DCFFF", Light: "#005986"}

	Yellow    = lipgloss.AdaptiveColor{Dark: "#FFFF00", Light: "#665500"}
	YellowDim = lipgloss.AdaptiveColor{Dark: "#B3B39A", Light: "#505050"}
	YellowSel = lipgloss.AdaptiveColor{Dark: "#292900", Light: "#FFF4BB"}
	Red       = lipgloss.AdaptiveColor{Dark: "#FF7474", Light: "#A61919"}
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

// Box holds the outer dimensions constant, including the title and border.
func Box(w, h int, title, body string, focus bool) string {
	w, h = max(w, 6), max(h, 3)
	line, label := Dim().Foreground(MutedBorder), Dim()
	if focus {
		line, label = Text(), Text().Bold(true)
		title = "› " + title
	}
	name := label.MaxWidth(w - 5).Render(title)
	top := line.Render("╭─ ") + name + line.Render(" "+strings.Repeat("─", max(0, w-5-lipgloss.Width(name)))+"╮")
	content := lipgloss.NewStyle().Width(w - 4).Height(h - 2).MaxWidth(w - 4).MaxHeight(h - 2).Render(body)
	rows := strings.Split(content, "\n")
	bar := line.Render("│")
	for i, row := range rows {
		rows[i] = bar + " " + row + " " + bar
	}
	return top + "\n" + strings.Join(rows, "\n") + "\n" + line.Render("╰"+strings.Repeat("─", w-2)+"╯")
}

func Loading(s string) string {
	frames := []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")
	return Text().Render(string(frames[time.Now().UnixMilli()/150%int64(len(frames))]) + " " + s + "…")
}

func Brand() string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#080802")).Background(lipgloss.Color("#FFFF00")).Render(" ◆ LAZYSWAP ")
}
