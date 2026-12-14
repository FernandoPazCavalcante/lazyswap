package mainscreen

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/FernandoPazCavalcante/lazyswap/internal/mcp"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
	tea "github.com/charmbracelet/bubbletea"
)

type desk struct {
	updates                chan swap.Progress
	events                 []event
	cursor, filter         int
	query                  string
	testing, tested, ready bool
	sessions               []mcp.SessionStatus
	market                 market
	lastRead               time.Time
}
type pulse time.Time

func tick() tea.Cmd {
	return tea.Tick(160*time.Millisecond, func(t time.Time) tea.Msg { return pulse(t) })
}
func readSessions() tea.Msg { return mcp.Sessions() }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch v := msg.(type) {
	case pulse:
		m.drainProgress()
		if time.Time(v).Sub(m.lastRead) > 3*time.Second {
			m.lastRead = time.Time(v)
			return m, tea.Batch(tick(), readSessions)
		}
		return m, tick()
	case []mcp.SessionStatus:
		m.sessions = v
		if m.mode == modeSessions {
			m.cursor = max(0, min(m.cursor, len(v)-1))
		}
		return m, nil
	case market:
		if m.mode == modeMarket && v.id == m.market.id {
			m.market = v
		}
		return m, nil
	}
	next, cmd := m.dispatch(msg)
	next.track(msg)
	return next, cmd
}

func (m *Model) track(msg tea.Msg) {
	switch v := msg.(type) {
	case balancesFetchedMsg:
		if v.request == m.balanceRequest && v.chain == m.chainKey && m.current != nil && m.current.Address == v.walletAddress {
			m.record("Wallet", "Refresh "+shortAddr(v.walletAddress), v.err != nil)
		}
	case createdMsg:
		m.record("Wallet", "Create wallet", v.err != nil)
	case importedMsg:
		m.record("Wallet", "Import wallet", v.err != nil)
	case deletedMsg:
		m.record("Wallet", "Remove wallet", v.err != nil)
	case exported:
		m.record("Wallet", "Encrypted backup", v.err != nil)
	case monitorAddedMsg:
		m.record("Alerts", "Add alert", v.err != nil)
	case monitorRemovedMsg:
		m.record("Alerts", "Remove alert", v.err != nil)
	case serverChecked:
		m.record("AI", "Local server check", !bool(v))
	default:
		m.trackSwap(msg)
	}
}
func (m *Model) trackSwap(msg tea.Msg) {
	switch v := msg.(type) {
	case swapQuoteMsg:
		if v.id == m.swapRequest && m.mode == modeSwap && m.swap.Previewing() {
			m.record("Swaps", "Request quote", v.err != nil)
		}
	case swapExecMsg:
		m.record("Swaps", "Swap "+shortAddr(v.result.TxHash), !v.result.Success)
	}
}

var filters = []string{"All", "Wallet", "Swaps", "Alerts", "AI"}

func (m Model) activityRows(n int, filter bool) string {
	rows := []string{}
	for _, e := range m.events {
		if filter && m.filter != 0 && e.category != filters[m.filter] {
			continue
		}
		rows = append(rows, theme.Dim().Render(fmt.Sprintf("%s   %-7s ", e.at.Format("15:04:05"), e.category))+e.description)
	}
	if len(rows) == 0 {
		return theme.Dim().Render("No activity yet. Events stay in memory until you quit.")
	}
	if !filter {
		return strings.Join(rows[:min(n, len(rows))], "\n")
	}
	return window(rows, m.cursor, n)
}
func window(rows []string, cursor, n int) string {
	if len(rows) == 0 {
		return "No matches. Try wallet, swap or AI."
	}
	cursor = min(cursor, len(rows)-1)
	start := max(0, cursor-n+1)
	return menu(cursor-start, rows[start:min(len(rows), start+n)]...)
}

type action struct{ label, key string }

var actions = []action{
	{"Swap tokens", "s"}, {"Get swap quote", "quote"}, {"Compare Bitcoin swap estimates", "4"}, {"Configure swap tolerance and network", "3"},
	{"Connect Claude Code", "claude"}, {"Connect Codex", "codex"}, {"Other MCP client", "other"}, {"Browse AI prompts", "prompts"},
	{"Manage price alerts", "2"}, {"Show wallets and tokens", "1"}, {"Create wallet", "c"}, {"Import wallet", "i"}, {"Backup and export wallet", "b"}, {"Session history", "h"}, {"Keyboard help", "?"},
}

func (m Model) matches() []action {
	var matches []action
	for _, a := range actions {
		if strings.Contains(strings.ToLower(a.label), strings.ToLower(m.query)) {
			matches = append(matches, a)
		}
	}
	return matches
}

func (m Model) toolView() string {
	n := min(10, m.height-9)
	switch m.mode {
	case modePalette:
		labels := []string{}
		for _, a := range m.matches() {
			label := a.label
			if len(a.key) == 1 {
				label = fmt.Sprintf("%-36s [%s]", label, a.key)
			}
			labels = append(labels, label)
		}
		return m.dialog("Command palette", "> "+m.query+"_\n\n"+window(labels, m.cursor, n)+"\n\n[↑↓] Move    [Enter] Open    [Esc] Cancel")
	case modeHistory:
		return m.dialog("History   /   last 40 session events", "[← →] Filter   "+filters[m.filter]+"\n\n"+m.activityRows(n, true)+"\n\n[↑↓] Scroll    [Esc] Close")
	case modeMarket:
		return m.marketView()
	default:
		return m.agentTool()
	}
}
func (m Model) toolKey(msg tea.Msg) (Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if k.Type == tea.KeyEsc {
		m.mode = modeNormal
		return m, nil
	}
	switch m.mode {
	case modePalette:
		return m.paletteKey(k)
	case modeMarket:
		return m.marketKey(k)
	case modeHistory:
		switch k.String() {
		case "left", "right", "tab":
			step := 1
			if k.String() == "left" {
				step = -1
			}
			m.filter = (m.filter + step + len(filters)) % len(filters)
			m.cursor = 0
		case "up":
			m.cursor = max(0, m.cursor-1)
		case "down":
			count := 0
			for _, e := range m.events {
				if m.filter == 0 || e.category == filters[m.filter] {
					count++
				}
			}
			m.cursor = max(0, min(count-1, m.cursor+1))
		}
	default:
		return m.agentKey(k)
	}
	return m, nil
}

func (m Model) paletteKey(k tea.KeyMsg) (Model, tea.Cmd) {
	matches := m.matches()
	switch k.Type {
	case tea.KeyUp:
		m.cursor = max(0, m.cursor-1)
	case tea.KeyDown:
		m.cursor = max(0, min(len(matches)-1, m.cursor+1))
	case tea.KeyBackspace:
		r := []rune(m.query)
		m.query = string(r[:max(0, len(r)-1)])
		m.cursor = 0
	case tea.KeyEnter:
		if len(matches) > 0 {
			return m.openAction(matches[m.cursor].key)
		}
	case tea.KeyRunes, tea.KeySpace:
		if k.Type == tea.KeySpace && len(k.Runes) == 0 {
			k.Runes = []rune{' '}
		}
		for _, r := range k.Runes {
			if unicode.IsPrint(r) && len(m.query) < 32 {
				m.query += string(r)
			}
		}
		m.cursor = 0
	}
	return m, nil
}

func (m Model) openAction(key string) (Model, tea.Cmd) {
	m.mode = modeNormal
	m.errMsg = ""
	switch key {
	case "claude", "codex", "other", "prompts":
		m.aiChoice = map[string]int{"codex": 1, "other": 2}[key]
		m.activeTab, m.focus = tabAI, focusRight
		m.applyFocusStyles()
		if key == "prompts" {
			m.mode = modePrompts
			m.cursor = 0
		}
		return m, nil
	case "quote":
		next, cmd := m.openSwapOverlay()
		if next.mode == modeSwap {
			next.swap.PreviewOnly()
		}
		return next, cmd
	case "c", "i", "b", "s":
		m.activeTab, m.focus = tabTokens, focusLeft
		m.applyFocusStyles()
		if key == "b" && m.current == nil {
			m.errMsg = "Create or import a wallet first."
			return m, nil
		}
	}
	next, cmd, _ := m.handleNormalKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
	return next, cmd
}

func (m *Model) drainProgress() {
	for {
		select {
		case p := <-m.updates:
			m.swap, _ = m.swap.Update(p)
		default:
			return
		}
	}
}
