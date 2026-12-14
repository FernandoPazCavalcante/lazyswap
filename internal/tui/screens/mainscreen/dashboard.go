package mainscreen

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) pageWidth() int {
	if m.width >= 116 {
		return m.width - 39
	}
	return m.width
}
func (m Model) cardHeight() int {
	if m.width < 80 || m.height < 24 {
		return 0
	}
	if m.height >= 32 {
		return 5
	}
	return 4
}
func (m Model) logHeight() int {
	if m.width >= 80 && m.height >= 32 {
		return min(9, m.height-25)
	}
	return 0
}
func (m Model) workspace() string {
	parts := []string{m.header()}
	if m.activeTab != tabTokens {
		page := m.activeTabView()
		if m.pageWidth() < m.width {
			page = lipgloss.JoinHorizontal(lipgloss.Top, page, m.sidebar())
		}
		return strings.Join(append(parts, page), "\n")
	}
	if m.cardHeight() != 0 {
		parts = append(parts, m.cards())
	}
	switch {
	case m.width >= 80:
		parts = append(parts, lipgloss.JoinHorizontal(lipgloss.Top, m.panel.View(), m.tokens.View()))
	case m.focus == focusLeft:
		parts = append(parts, m.panel.View())
	default:
		parts = append(parts, m.tokens.View())
	}
	if h := m.logHeight(); h > 0 {
		parts = append(parts, theme.Box(m.width, h, "Activity   /   this session   [h] History", m.activityRows(h-2, false), false))
	}
	return strings.Join(parts, "\n")
}

func (m Model) header() string {
	title := theme.Brand()
	if m.width >= 80 {
		title += theme.Dim().Render("  Trading Terminal")
	}
	status := theme.Dim().Render(m.chainName())
	if m.current != nil {
		a := m.current.Address
		switch {
		case m.tokens.Loading():
			status += theme.Loading(" Updating")
		case m.balanceErr[a]:
			status += theme.Error().Render(" ! Offline")
		case !m.balanceAt[a].IsZero():
			status += theme.Text().Foreground(theme.Green).Render(" ✓ " + m.balanceAt[a].Format("15:04:05"))
		}
	}
	status += theme.Text().Foreground(theme.Amber).Render("  [ BETA ] ")
	tabs := []string{}
	for _, t := range m.availableTabs() {
		name := t.Label
		if m.width < 80 {
			name = []string{"Tokens", "Alerts", "Prefs", "BTC", "AI"}[t.Num-1]
		}
		label := fmt.Sprintf("[%d] %s", t.Num, name)
		if t.Num == int(m.activeTab) {
			label = theme.SelectedRow().Render(">" + label)
		} else {
			label = theme.Dim().Render(" " + label)
		}
		tabs = append(tabs, label)
	}
	heading := ""
	if m.width >= 80 {
		heading = theme.Text().Bold(true).Render(" TRADING DESK")
	}
	return spread(m.width, title, status) + "\n" + spread(m.width, heading, strings.Join(tabs, " "))
}
func spread(w int, a, b string) string {
	return lipgloss.NewStyle().MaxWidth(w).MaxHeight(1).Render(a + strings.Repeat(" ", max(0, w-lipgloss.Width(a)-lipgloss.Width(b))) + b)
}

func portfolio(bs []balance.TokenBalance) (value, gas, note string) {
	gas, value, note = "—", "—", "No prices"
	total, n := 0.0, 0
	for _, b := range bs {
		if b.Address == balance.NativeAddress {
			gas = b.Balance + " " + b.Symbol
		}
		usd, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimPrefix(b.USDValue, "$"), ",", ""), 64)
		if err == nil && usd >= 0 && !math.IsInf(total+usd, 0) {
			total += usd
			n++
		}
	}
	if n > 0 {
		value = balance.FormatUSD(total)
		note = "Est. USD"
		if n < len(bs) {
			note = "Partial estimate"
		}
	}
	return
}

func (m Model) cards() string {
	value, gas, note := "—", "—", "No wallet"
	if m.current != nil {
		a := m.current.Address
		value, gas, note = portfolio(m.balanceCache[a])
		if m.tokens.Loading() {
			note = "Refreshing…"
		}
		if m.balanceErr[a] {
			note = "Stale · r retry"
			if m.balanceAt[a].IsZero() {
				note = "No data · retry"
			}
		}
	}
	alerts, link := m.alerts.Summary()
	access, client := m.access()
	cells := [][3]string{{"Portfolio value", value, note}, {"Gas balance", gas, "Native token"}, {"Price alerts", alerts, link}, {"AI access", access, client}}
	parts := []string{}
	for i, c := range cells {
		w := (i+1)*m.width/4 - i*m.width/4
		style := theme.Text()
		if i == 3 {
			style = style.Foreground(theme.Violet)
		}
		if i == 2 {
			style = style.Foreground(theme.Blue)
		}
		if lipgloss.Width(c[1]) > w-4 {
			c[1] = "See balances"
		}
		body := style.Bold(true).MaxWidth(w-4).Render(c[1]) + "\n" + theme.Dim().MaxWidth(w-4).Render(c[2])
		if m.cardHeight() == 5 {
			body = "\n" + body
		}
		parts = append(parts, theme.Box(w, m.cardHeight(), c[0], body, false))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}
func (m Model) walletContext() string {
	addr, def := "None", "Not set"
	if m.current != nil {
		addr = shortAddr(m.current.Address)
	}
	if m.defaultWallet != "" {
		def = shortAddr(m.defaultWallet) + " (missing)"
		for _, w := range m.wallets {
			if strings.EqualFold(w.Address, m.defaultWallet) {
				def = shortAddr(m.defaultWallet)
				break
			}
		}
	}
	return "Selected   " + addr + "\nDefault    " + def + "\nNetwork    " + m.chainName()
}
func (m Model) sidebar() string {
	tips := map[tab]string{
		tabAI:       "[t] checks the local server only.\nVerify registration in your client.\n\nNever share recovery words,\nprivate keys or passwords.",
		tabSettings: "[f] saves the selected wallet.\nBrowsing wallets leaves the saved\ndefault unchanged.\n\n[X] Reset preferences only.",
		tabAlerts:   "Price alerts send notifications.\nThey never sell your tokens.\n\nKeep Telegram links private.",
		tabSwapBTC:  "Compare estimates before sharing\na recipient. An estimate does not\nsend funds.",
	}
	return theme.Box(39, m.height-4, "Trading context", "\n"+m.walletContext()+fmt.Sprintf("\nTolerance  %g%%\n\n", m.slippage)+theme.Dim().Render(tips[m.activeTab]), false)
}

type event struct {
	at                    time.Time
	category, description string
}

func (m *Model) record(category, description string, failed bool) {
	prefix := "✓ "
	if failed {
		prefix = "! "
		description += " failed"
	}
	row := event{time.Now(), category, prefix + description + "   /   " + m.chainKey}
	m.events = append([]event{row}, m.events[:min(39, len(m.events))]...)
}
