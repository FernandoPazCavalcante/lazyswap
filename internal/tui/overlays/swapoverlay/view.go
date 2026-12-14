package swapoverlay

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"

	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
)

// View renders the overlay centred over the available area.
func (m Model) View() string {
	body := m.bodyForStep()
	help := theme.Dim().Render(m.helpForStep())

	box := theme.Border(true).
		Padding(1, 2).MaxWidth(max(28, m.width)).
		Render(lipgloss.JoinVertical(lipgloss.Left,
			theme.Text().Bold(true).Render(m.titleForStep()),
			"",
			body,
			"",
			help,
		))

	if m.width == 0 || m.height == 0 {
		return box
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) titleForStep() string {
	switch m.step {
	case stepFrom:
		return "Swap — choose source token"
	case stepTo:
		return fmt.Sprintf("Swap — choose destination (from %s)", m.selectedFrom.Symbol)
	case stepAmount:
		return fmt.Sprintf("Swap %s → %s — USD amount", m.selectedFrom.Symbol, m.selectedTo.Symbol)
	case stepPreview:
		return fmt.Sprintf("Swap %s → %s — preview", m.selectedFrom.Symbol, m.selectedTo.Symbol)
	case stepExecuting:
		return "Swap — executing"
	case stepDone:
		return "Swap — result"
	}
	return ""
}

func (m Model) bodyForStep() string {
	switch m.step {
	case stepFrom:
		return m.from.View()
	case stepTo:
		return m.to.View()
	case stepAmount:
		return m.amount.View() + "\n" + theme.Error().Render(m.quoteErr)
	case stepPreview:
		return m.previewBody()
	case stepExecuting:
		return theme.Text().Render(m.execMsg)
	case stepDone:
		return m.doneBody()
	}
	return ""
}

func (m Model) previewBody() string {
	if m.details && m.risk != nil {
		return safety.FormatReport(*m.risk)
	}
	if m.quoteErr != "" {
		return theme.Error().Render("Could not get a price. No transaction was sent.\n" + m.quoteErr)
	}
	if m.quote == nil {
		return theme.Dim().Render("Loading quote…")
	}
	q := m.quote
	lines := []string{
		fmt.Sprintf("Network        %s\nWallet         %s", m.network, m.address), fmt.Sprintf("You pay        %s", q.USDAmountFormatted),
		fmt.Sprintf("From           %s %s   %s", q.FromTokenAmount, q.FromToken.Symbol, q.FromTokenPriceLine),
		fmt.Sprintf("You receive    %s %s", q.EstimatedOutput, q.ToToken.Symbol),
		fmt.Sprintf("Minimum        %s %s   (tolerance %.2f%%)", q.MinOutput, q.ToToken.Symbol, q.Slippage),
	}
	if q.NeedsApproval {
		lines = append(lines, theme.Dim().Render("An extra token approval will be sent automatically."))
	}
	if line := m.riskLine(); line != "" {
		lines = append(lines, "", line)
	}
	lines = append(lines, "Network fees apply. Sending cannot be undone.")
	if m.needsWarning() {
		lines = append(lines, "[!] High or unknown risk. Press R to acknowledge.")
	}
	if !m.needsWarning() && !m.riskPending {
		if m.confirm {
			lines = append(lines, "  Go back", "> Confirm swap")
		} else {
			lines = append(lines, "> Go back", "  Confirm swap")
		}
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// riskLine renders the safety verdict for the preview: empty when no check
// applies, dim while pending or unknown, error-styled on HIGH risk.
func (m Model) riskLine() string {
	if m.riskPending {
		return theme.Dim().Render("safety: checking token risk…")
	}
	if m.risk == nil {
		return ""
	}
	if m.risk.Unknown {
		return theme.Dim().Render("Token risk unknown. The check could not be completed.")
	}
	s := safety.FormatReport(*m.risk)
	if len(m.risk.Flags) > 2 {
		s = fmt.Sprintf("Token risk %s (%d/100). %d warnings. Press v for details.", m.risk.Level, m.risk.Score, len(m.risk.Flags))
	}
	if m.risk.Level == safety.LevelHigh {
		return theme.Error().Render(s)
	}
	return theme.Text().Render(s)
}

func (m Model) doneBody() string {
	if m.execRes == nil {
		return ""
	}
	return swap.FormatSwapResult(*m.execRes)
}

func (m Model) helpForStep() string {
	switch m.step {
	case stepFrom, stepTo:
		return "↑/↓ navigate  ·  enter: select  ·  esc: back"
	case stepAmount:
		return "enter: get quote  ·  esc: back"
	case stepPreview:
		if m.details {
			return "v Return to review   Esc Back"
		}
		if m.quoteErr != "" {
			return "r Retry   Esc Edit amount"
		}
		if m.quote == nil || m.riskPending || m.needsWarning() {
			return "Esc Back"
		}
		return "Up/Down Choose   Enter Select   y Confirm   Esc Back"
	case stepExecuting:
		return "waiting for receipt…"
	case stepDone:
		return "any key to close"
	}
	return ""
}
