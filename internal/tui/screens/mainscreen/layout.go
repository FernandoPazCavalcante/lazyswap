package mainscreen

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	qrcode "github.com/skip2/go-qrcode"

	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/rightpanel"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
)

// ─── Tabs ──────────────────────────────────────────────────────────────────────

// availableTabs returns the right-panel tabs in shortcut order.
func (m Model) availableTabs() []rightpanel.Tab {
	return []rightpanel.Tab{
		{Num: int(tabTokens), Label: "Tokens"},
		{Num: int(tabAlerts), Label: "Alerts"},
		{Num: int(tabSettings), Label: "Settings"},
		{Num: int(tabSwapBTC), Label: "Bitcoin quotes"},
		{Num: int(tabAI), Label: "Connect AI"},
	}
}

// tabExists reports whether n maps to an enabled tab.
func (m Model) tabExists(n int) bool {
	for _, t := range m.availableTabs() {
		if t.Num == n {
			return true
		}
	}
	return false
}

// capturingInput reports whether the active tab is currently editing a text
// field — when true, number keys are typed into the field rather than treated
// as tab-switch shortcuts.
func (m Model) capturingInput() bool {
	switch m.activeTab {
	case tabSettings:
		return m.settings.Capturing()
	case tabSwapBTC:
		return m.swapbtc.Capturing()
	default:
		return false
	}
}

// rightColumn renders the tab header stacked above the active tab's body.
func (m Model) rightColumn() string {
	tabs := m.availableTabs()
	bar := rightpanel.Header(int(m.activeTab), tabs)
	if len(bar) > m.rightWidth() {
		bar = rightpanel.Header(int(m.activeTab), []rightpanel.Tab{{Num: 1, Label: "Tokens"}, {Num: 2, Label: "Alerts"}, {Num: 3, Label: "Prefs"}, {Num: 4, Label: "BTC"}, {Num: 5, Label: "AI"}})
	}
	header := theme.Text().MaxWidth(m.rightWidth()).Render(bar)
	return lipgloss.JoinVertical(lipgloss.Left, header, m.activeTabView())
}

// activeTabView returns the View of whichever tab is currently selected.
func (m Model) activeTabView() string {
	switch m.activeTab {
	case tabAI:
		return m.aiView()
	case tabAlerts:
		return m.alerts.View()
	case tabSettings:
		return m.settings.View()
	case tabSwapBTC:
		return m.swapbtc.View()
	default:
		return m.tokens.View()
	}
}

// onTabActivated returns any command to run when a tab becomes active (e.g.
// loading balances for the tokens tab). Later phases hook settings / swapBTC.
func (m *Model) onTabActivated() tea.Cmd {
	switch m.activeTab {
	case tabTokens:
		return m.balancesCmdForCurrent()
	case tabSwapBTC:
		// Seed the source list from cache; fetch if we have nothing yet.
		if m.current != nil {
			if cached, ok := m.balanceCache[m.current.Address]; ok {
				m.swapbtc.SetBalances(cached)
			}
		}
		return m.balancesCmdForCurrent()
	case tabAlerts:
		return m.alertsRefreshCmd()
	default:
		return nil
	}
}

// ─── View ────────────────────────────────────────────────────────────────────

func (m Model) sizeWarning() string {
	if m.width == 0 {
		return ""
	}
	w, h := 48, 16
	switch m.mode {
	case modeSeed, modeSwap:
		w, h = 80, 24
	}
	if m.width >= w && m.height >= h {
		return ""
	}
	if m.confirmQuit {
		return "Discard changes and quit?\ny Quit   Esc Keep editing"
	}
	return fmt.Sprintf("Enlarge to %d x %d or run lazyswap --plain.\nCtrl+C Quit", w, h)
}

func (m Model) View() string {
	if msg := m.sizeWarning(); msg != "" {
		return msg
	}
	if m.confirmQuit {
		return m.dialog("Discard changes and quit?", "y Quit    Esc Keep editing")
	}
	if m.switching {
		return m.dialog("Switching network...", "Please wait.")
	}
	if m.saving {
		return m.dialog("Updating wallets...", "Please wait.")
	}
	if m.mode >= modeSetup {
		return m.dialogContent()
	}
	if m.mode == modeImport {
		return m.imp.View()
	}
	if m.mode == modeSwap {
		return m.swap.View()
	}
	if m.mode == modeWalletQR {
		return m.walletQRView()
	}
	if m.mode == modeSeed {
		return m.seed.View()
	}

	return m.dashboard()
}

func (m Model) dashboard() string {
	body := lipgloss.JoinHorizontal(lipgloss.Top, m.panel.View(), m.rightColumn())
	if m.width < 80 {
		body = m.panel.View()
		if m.focus == focusRight {
			body = m.rightColumn()
		}
	}

	if m.mode == modeConfirmCreate || m.mode == modeConfirmDelete {
		var prompt string
		switch m.mode {
		case modeConfirmCreate:
			prompt = "Create a new wallet? (y/n)"
		case modeConfirmDelete:
			if m.current == nil {
				prompt = ""
			} else {
				prompt = fmt.Sprintf("Remove %s from this device?\nYou need your backup to restore it.\ny Remove   Esc Cancel", shortAddr(m.current.Address))
			}
		}
		overlay := theme.Border(true).
			Padding(1, 3).
			Background(theme.YellowSel).
			Render(theme.Text().Bold(true).Render(prompt))
		if m.width > 0 && m.height > 0 {
			return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, overlay)
		}
		return overlay
	}

	// Always render an error row (empty when no error) so panel heights stay
	// stable as errors come and go. The same row doubles as a transient notice
	// line (e.g. "copied …") when there's no error to show.
	errLine := ""
	if m.errMsg != "" {
		errLine = theme.Error().Render(m.errMsg)
	} else if m.notice != "" {
		errLine = theme.Text().Render(m.notice)
	}
	status := m.renderStatusBar()

	if errLine == "" {
		errLine = theme.Dim().Render(m.actions())
	}
	return lipgloss.JoinVertical(lipgloss.Left, body, lipgloss.NewStyle().MaxWidth(m.width).Render(errLine), status)
}

// walletQRView renders the full-screen, centered overlay showing the active
// wallet's address as scannable QR plus the raw string, with a copy hint.
// The QR is drawn inverse (dark modules on a yellow field) so it keeps the
// conventional dark-on-light orientation that every scanner expects.
func (m Model) walletQRView() string {
	if m.current == nil {
		return ""
	}
	addr := m.current.Address

	var qr string
	if q, err := qrcode.New(addr, qrcode.Medium); err != nil {
		qr = theme.Error().Render("QR error: " + err.Error())
	} else {
		qr = theme.Text().Render(q.ToSmallString(true))
	}

	if m.height < lipgloss.Height(qr)+9 || m.width < 60 {
		qr = "Enlarge the window to show the QR code."
	}
	status := theme.Dim().Render("c Copy   Esc Close")
	if m.walletCopyStatus != "" {
		status = theme.Text().Bold(true).Render(m.walletCopyStatus)
	}

	content := lipgloss.JoinVertical(lipgloss.Center,
		theme.Text().Bold(true).Render("Wallet Address"),
		"",
		qr,
		theme.Text().Render(addr),
		"",
		status,
	)
	box := theme.Border(true).Width(min(m.width-2, 62)).Padding(1, 1).Render(content)
	if m.width > 0 && m.height > 0 {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
	}
	return box
}

func (m Model) rightWidth() int {
	if m.width < 80 {
		return m.width
	}
	return m.width - m.width/3
}

func (m Model) actions() string {
	if m.focus == focusLeft {
		return " c Create   i Import   b Backup & export   d Delete   Enter Address"
	}
	switch m.activeTab {
	case tabAlerts:
		return " R Register   a New alert   t Telegram   r Refresh"
	case tabAI:
		return " c Copy command   t Test server"
	case tabSettings:
		return " Enter Select   f Set default   p Data location"
	case tabSwapBTC:
		return " Quotes only. No Bitcoin will be sent."
	}
	return " s Swap   r Refresh   a Alert   y Copy address"
}

func (m Model) renderStatusBar() string {
	focus := "Wallets"
	if m.focus == focusRight {
		focus = m.availableTabs()[int(m.activeTab)-1].Label
	}
	hint := strings.Join([]string{"> " + focus, "Up/Down Move", "Tab Focus", "1-5 Tabs", "? Help", "Ctrl+C Quit"}, "  ")
	if m.width < lipgloss.Width(hint) {
		hint = "> " + focus + "  Tab Focus  ? Help  ^C Quit"
	}
	return theme.Dim().MaxWidth(m.width).Render(hint)
}
