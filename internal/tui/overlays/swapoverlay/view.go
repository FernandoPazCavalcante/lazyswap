package swapoverlay

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
)

// View renders the overlay centred over the available area.
func (m Model) View() string {
	body := m.bodyForStep()
	help := theme.Dim().Render(m.helpForStep())

	w := min(80, max(40, m.width))
	body = lipgloss.NewStyle().Width(w - 4).Render(body)
	box := theme.Box(w, min(max(20, m.height), lipgloss.Height(body)+6), m.titleForStep(), "\n"+body+"\n\n"+help, true)
	if m.width == 0 || m.height == 0 {
		return box
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func (m Model) titleForStep() string {
	switch m.step {
	case stepFrom:
		return "Swap   /   1 of 3   Choose source"
	case stepTo:
		return fmt.Sprintf("Swap   /   1 of 3   Choose destination for %s", m.selectedFrom.Symbol)
	case stepAmount:
		return fmt.Sprintf("Swap   /   2 of 3   %s → %s   Amount", m.selectedFrom.Symbol, m.selectedTo.Symbol)
	case stepPreview:
		return fmt.Sprintf("Review swap   /   3 of 3   %s → %s", m.selectedFrom.Symbol, m.selectedTo.Symbol)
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
		return m.amountBody()
	case stepPreview:
		return m.previewBody()
	case stepExecuting:
		return fmt.Sprintf("%s → %s    /    %s\n\n%s\n%s\n\nElapsed   %ds\nDo not submit again while this is pending.", m.selectedFrom.Symbol, m.selectedTo.Symbol, m.network, theme.Loading(m.execMsg), m.execHash, int(time.Since(m.started).Seconds()))
	case stepDone:
		return m.doneBody()
	}
	return ""
}

func (m Model) amountBody() string {
	t := m.selectedFrom
	unit := "[ USD ]    " + t.Symbol
	if m.tokenInput {
		unit = "USD    [ " + t.Symbol + " ]"
	}
	return fmt.Sprintf("Network     %s\nAvailable   %s %s   %s\n\nSpend in    %s\n\n> %s\n\n[Alt+1] 25%%    [Alt+2] 50%%    [Alt+3] 75%%    [Alt+4] MAX\nKeep native tokens for fees. MAX is for non-native tokens.\n%s", m.network, t.Balance, t.Symbol, t.USDValue, unit, m.amount.View(), theme.Error().Render(m.quoteErr))
}
func (m Model) previewBody() string {
	if m.quoteErr != "" {
		return theme.Error().Render("Could not get a price. No transaction was sent.\n" + m.quoteErr)
	}
	q := m.quote
	if q == nil {
		return theme.Loading("Fetching quote")
	}
	if m.expired() {
		return theme.Error().Render("! Quote expired   00:00") + "\n\nPrevious estimate   " + q.EstimatedOutput + " " + q.ToToken.Symbol + "\nA new price is required. No transaction was sent."
	}
	if m.details && m.risk != nil {
		return safety.FormatReport(*m.risk)
	}
	if !m.termsFit() {
		return theme.Error().Render("Amounts too long for review. Edit the amount or choose another pair.")
	}
	w := min(72, max(32, m.width-8))
	pay := fmt.Sprintf("%s %s   %s\nBalance   %s %s", q.FromTokenAmount, q.FromToken.Symbol, q.USDAmountFormatted, m.selectedFrom.Balance, q.FromToken.Symbol)
	receive := fmt.Sprintf("%s %s\nMinimum   %s %s", q.EstimatedOutput, q.ToToken.Symbol, q.MinOutput, q.ToToken.Symbol)
	parts := []string{m.address + "   /   " + m.network, theme.Box(w, 4, "You pay", pay, false),
		theme.Box(w, 4, "You receive   /   estimate", theme.Text().Foreground(theme.Green).Render(receive), false)}
	parts = append(parts, fmt.Sprintf("Rate    %s    /    Tolerance %g%%", m.rate(), q.Slippage))
	if q.NeedsApproval {
		parts = append(parts, theme.Text().Foreground(theme.Amber).Render("! A separate approval for the input amount may be sent first."))
	}
	if line := m.riskLine(); line != "" {
		parts = append(parts, line)
	}
	sec := int(math.Ceil((time.Minute - time.Since(m.quotedAt)).Seconds()))
	parts = append(parts, fmt.Sprintf("Expires in %02d:%02d   Fees apply. Sending cannot be undone.", sec/60, sec%60))
	if m.quoteOnly {
		return strings.Join(append(parts, "Quote only. Trading is disabled for this preview."), "\n")
	}
	if m.needsWarning() {
		parts = append(parts, "! High or unknown risk. Press R to acknowledge.")
	}
	if !m.needsWarning() && !m.riskPending {
		choice := "> Go back          [ Confirm swap ]"
		if m.confirm {
			choice = "  Go back        > [ Confirm swap ]"
		}
		parts = append(parts, theme.SelectedRow().Render(choice))
	}
	return strings.Join(parts, "\n")
}

func (m Model) rate() string {
	q := m.quote
	from, _ := strconv.ParseFloat(q.FromTokenAmount, 64)
	to, _ := strconv.ParseFloat(q.EstimatedOutput, 64)
	if from <= 0 || to <= 0 {
		return "Unavailable"
	}
	return fmt.Sprintf("1 %s ≈ %.7g %s", q.FromToken.Symbol, to/from, q.ToToken.Symbol)
}

// riskLine renders the safety verdict for the preview: empty when no check
// applies, dim while pending or unknown, error-styled on HIGH risk.
func (m Model) riskLine() string {
	if m.riskPending {
		return theme.Loading("Checking token risk")
	}
	if m.risk == nil {
		return ""
	}
	if m.risk.Unknown {
		return theme.Dim().Render("Token risk unknown. The check could not be completed.")
	}
	s := fmt.Sprintf("Risk   %s (%d/100)   [v] Details", m.risk.Level, m.risk.Score)
	if m.risk.Level == safety.LevelHigh {
		return theme.Error().Render(s)
	}
	return theme.Text().Render(s)
}

func (m Model) doneBody() string {
	if m.execRes == nil {
		return ""
	}
	r := m.execRes
	if !r.Success {
		return theme.Error().Render("Swap not confirmed") + "\n\n" + r.Err + "\n" + m.execHash + "\n" + m.copyStatus
	}
	fee := "Gas used   " + r.GasUsed + " units"
	if m.fee != "" {
		fee = "Swap fee   " + m.fee
	}
	return fmt.Sprintf("✓ Transaction confirmed on %s\n\nPaid       %s\nMinimum    %s %s\n%s\nWallet     %s\n\nTransaction\n%s\n%s\nCheck refreshed balances for the actual amount received.", m.network, r.InputAmount, r.OutputAmount, r.ToToken, fee, m.address, r.TxHash, m.copyStatus)
}

func (m Model) helpForStep() string {
	switch m.step {
	case stepFrom, stepTo:
		return "↑/↓ navigate  ·  enter: select  ·  esc: back"
	case stepAmount:
		return "[u] Unit  [x] Reverse  [Enter] Get quote  [Esc] Back"
	case stepPreview:
		if m.expired() {
			return "[r] Refresh quote   [Esc] Edit amount"
		}
		if m.details {
			return "v Return to review   Esc Back"
		}
		if m.quoteErr != "" {
			return "r Retry   Esc Edit amount"
		}
		if m.quoteOnly || !m.termsFit() || m.quote == nil || m.riskPending || m.needsWarning() {
			return "Esc Back"
		}
		return "[← →] Choose   [Enter] Select   [v] Risk   [Esc] Back"
	case stepExecuting:
		return "waiting for receipt…"
	case stepDone:
		return "[c] Copy hash   [Enter] Return to portfolio"
	}
	return ""
}

// The review boxes reserve one line per amount. Never authorize a clipped trade.
func (m Model) termsFit() bool {
	q := m.quote
	if q == nil {
		return true
	}
	return lipgloss.Width(q.FromTokenAmount+" "+q.FromToken.Symbol+"   "+q.USDAmountFormatted) <= 68 &&
		lipgloss.Width("Minimum   "+q.MinOutput+" "+q.ToToken.Symbol) <= 68 &&
		lipgloss.Width(q.EstimatedOutput+" "+q.ToToken.Symbol) <= 68
}
