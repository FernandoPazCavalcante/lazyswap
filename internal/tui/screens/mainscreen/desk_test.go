package mainscreen

import (
	"github.com/FernandoPazCavalcante/lazyswap/internal/api"
	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/mcp"

	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
	"time"
)

func TestPaletteRoutesWithoutExecuting(t *testing.T) {
	m := newModel(t)
	m.SetSize(80, 24)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("codex")})
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.activeTab != tabAI || m.mode != modeNormal || m.aiChoice != 1 {
		t.Fatal("palette must navigate to Codex without running a command")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.activeTab != tabTokens || m.focus != focusLeft {
		t.Fatal("cannot get back to wallets")
	}
}
func TestDashboardDoesNotConflateUnavailableWithZero(t *testing.T) {
	value, _, note := portfolio([]balance.TokenBalance{{USDValue: "$1,234.56"}, {USDValue: ""}})
	if value != "$1,234.56" || !strings.Contains(note, "Partial") {
		t.Fatal(value, note)
	}
}

func TestHistoryLimitFilterAndStaleResponses(t *testing.T) {
	m := newModel(t)
	for range 44 {
		m, _ = m.Update(serverChecked(true))
	}
	m, _ = m.Update(monitorAddedMsg{symbol: "TEST"})
	if len(m.events) != 40 || m.events[0].category != "Alerts" {
		t.Fatal("activity limit or order")
	}
	m.filter = 4
	if strings.Contains(m.activityRows(8, true), "Add alert") {
		t.Fatal("filter ignored")
	}
	m.mode = modeMarket
	m.market.id = 2
	m, _ = m.Update(market{id: 1, chart: "stale"})
	if m.market.chart != "" {
		t.Fatal("stale chart")
	}
}

func TestMarketSortsSamples(t *testing.T) {
	now := time.Now()
	line := chart([]api.PriceSample{{At: now, USD: 3}, {At: now.Add(-time.Minute), USD: 2}, {USD: 0}})
	if !strings.Contains(line, "+50.00%") || !strings.Contains(line, "▁█") {
		t.Fatal(line)
	}
	if !strings.Contains(chart(nil), "Not enough") {
		t.Fatal("invented prices")
	}
}
func TestAgentPermissionsAreInformational(t *testing.T) {
	m := newModel(t)
	m, _ = m.Update(press("5"))
	m, _ = m.Update(press("v"))
	if m.mode != modeProfiles {
		t.Fatal("missing permissions")
	}
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil {
		t.Fatal("permission preview executed a command")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m, _ = m.Update(press("b"))
	m, _ = m.Update([]mcp.SessionStatus{{Profile: "Trader", Cap: 20, Limit: 60, Reserved: 17.5}})
	if !strings.Contains(m.budgetView(), "$42.50") {
		t.Fatal("incorrect remaining budget")
	}
	m, _ = m.Update([]mcp.SessionStatus{})
	if strings.Contains(m.budgetView(), "$42.50") {
		t.Fatal("expired session still visible")
	}
}
func TestPaletteDoesNotCapturePrivateInput(t *testing.T) {
	m, _ := newModel(t).Update(press("i"))
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if m.mode != modeImport || m.query != "" {
		t.Fatal("global shortcut overrode input")
	}
}
