// Package alerts implements the right-panel "Alerts" tab (tab 2): the token
// price monitor watchlist. The panel is a thin view over the backend monitor
// API — the parent screen runs every request and pushes results back in.
//
// Keys (when focused): j/k move, x remove, t Telegram link, R register.
// Tokens are added from the Tokens tab with 'a'.
package alerts

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/FernandoPazCavalcante/lazyswap/internal/api"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
)

// RegisterRequestMsg asks the parent to create a monitor account.
type RegisterRequestMsg struct{}
type TestRequestMsg struct{}

// RemoveRequestMsg asks the parent to delete a watchlist item.
type RemoveRequestMsg struct{ ID string }

// TelegramRequestMsg asks the parent to start Telegram linking.
type TelegramRequestMsg struct{}

// Model owns the alerts-tab state. All data is pushed by the parent.
type Model struct {
	registered       bool
	linked, removing bool
	loading          bool
	loaded           bool
	items            []api.WatchItem
	cursor           int
	link             *api.TelegramLink
	errMsg           string
	notice           string

	focused       bool
	width, height int
}

// New builds an empty alerts panel (parent populates it on activation).
func New() Model { return Model{} }

// Init satisfies tea.Model.
func (m Model) Init() tea.Cmd { return nil }

// SetSize stores the outer dimensions.
func (m *Model) SetSize(w, h int) { m.width, m.height = w, h }

// SetFocused toggles the focused border.
func (m *Model) SetFocused(b bool) { m.focused = b }

// SetRegistered records whether a monitor API key is held.
func (m *Model) SetRegistered(b bool) { m.registered = b }

// SetLoading marks a fetch as in-flight.
func (m *Model) SetLoading() {
	m.loading = true
	m.errMsg = ""
}

// SetItems records a freshly fetched watchlist.
func (m *Model) SetItems(items []api.WatchItem) {
	m.removing = false
	m.items = items
	m.loaded = true
	m.loading = false
	m.errMsg = ""
	if m.cursor >= len(items) {
		m.cursor = maxInt(len(items)-1, 0)
	}
}

// SetLink records a Telegram linking code to display.
func (m *Model) SetLink(l api.TelegramLink) {
	m.link = &l
	m.loading = false
	m.errMsg = ""
}

// SetNotice shows a transient confirmation line.
func (m *Model) SetNotice(s string) {
	m.notice = s
	m.loading = false
}

// SetError records a failed request.
func (m *Model) SetError(s string) {
	m.removing = false
	m.errMsg = s
	m.loading = false
}

// Update handles navigation and emits request messages for the parent.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if m.loading {
		return m, nil
	}
	if m.removing {
		m.removing = false
		if k.String() == "y" && m.cursor < len(m.items) {
			id := m.items[m.cursor].ID
			return m, func() tea.Msg { return RemoveRequestMsg{ID: id} }
		}
		return m, nil
	}
	return m.action(k.String())
}

func (m Model) action(key string) (Model, tea.Cmd) {
	switch key {
	case "j", "down":
		if m.cursor < len(m.items)-1 {
			m.cursor++
		}
	case "k", "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case "R":
		if !m.registered {
			m.SetLoading()
			return m, func() tea.Msg { return RegisterRequestMsg{} }
		}
	case "x":
		if m.errMsg == "" && m.registered && m.cursor < len(m.items) {
			m.removing = true
		}
	case "T":
		if m.linked {
			return m, func() tea.Msg { return TestRequestMsg{} }
		}
	case "t":
		if m.registered {
			return m, func() tea.Msg { return TelegramRequestMsg{} }
		}
	}
	return m, nil
}

// View renders the watchlist.
func (m Model) View() string {
	return theme.Box(m.width, m.height, "Price alerts", "\n"+m.body(), m.focused)
}

func (m Model) Summary() (string, string) {
	if !m.registered {
		return "Not set up", "[R] in Alerts"
	}
	if !m.loaded || m.errMsg != "" {
		return "Unknown", "[2] Refresh"
	}
	n := 0
	for _, item := range m.items {
		if item.IsActive {
			n++
		}
	}
	status := "Link Telegram"
	if m.linked {
		status = "Telegram linked"
	}
	return fmt.Sprintf("%d active", n), status
}

func (m Model) body() string {
	switch {
	case m.loading:
		return theme.Loading("Connecting to price alerts")
	case m.errMsg != "":
		return theme.Error().Render(m.errMsg)
	case !m.registered:
		return "No active alerts\n\nGet notified when a token moves by a percentage you choose.\n\n[R] Create a free alert account\n[a] Create an alert after registration\n[t] Link Telegram for delivery\n\nAlerts only send notifications. They do not sell tokens."
	case m.removing:
		it := m.items[m.cursor]
		return fmt.Sprintf("Stop monitoring %s on %s?\n\nRule    %s %g%%\n\nYour tokens and other alerts stay unchanged.\n\n[Esc] Cancel    [y] Remove this alert", it.TokenSymbol, it.ChainKey, it.Direction, it.ThresholdPct)
	}
	state := "Telegram not connected. Press t to link."
	if m.linked {
		state = "Telegram linked. Press T to send a test."
	}
	rows := []string{theme.Text().Render("Notifications only. No automatic selling."), state, ""}
	if len(m.items) > 0 {
		rows = append(rows, theme.Dim().Render("  Asset       Chain      Rule               State"))
	}
	if len(m.items) == 0 && m.loaded {
		rows = append(rows, theme.Dim().Render("Press a to create your first alert."))
	}
	pageSize := max(1, m.height-12)
	if m.link != nil {
		pageSize = max(1, pageSize-6)
	}
	start := max(0, m.cursor-pageSize+1)
	for i := start; i < min(len(m.items), start+pageSize); i++ {
		it := m.items[i]
		status := "Active"
		if !it.IsActive {
			status = "Paused"
		}
		line := fmt.Sprintf("%-11s %-10s %-18s %s", it.TokenSymbol, it.ChainKey, fmt.Sprintf("%s %g%%", it.Direction, it.ThresholdPct), status)
		if i == m.cursor {
			rows = append(rows, theme.Text().Render("▸ "+line))
		} else {
			rows = append(rows, theme.Dim().Render("  "+line))
		}
	}
	rows = append(rows, "")
	if m.link != nil {
		rows = append(rows,
			theme.Text().Render("Open this private link on your device. Press Start.\nExpires "+m.link.ExpiresAt+"\nPress r to check the link."),
			theme.Dim().Render(m.link.DeepLink),
		)
	}
	if m.notice != "" {
		rows = append(rows, theme.Text().Render(m.notice))
	}
	rows = append(rows, theme.Dim().Render("a Add   x Remove   r Refresh"))
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (m *Model) SetLinked(linked bool) {
	m.linked = linked
	if linked {
		m.link = nil
	}
}

func (m Model) Confirming() bool { return m.removing }
