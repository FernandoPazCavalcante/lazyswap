package mainscreen

import (
	"fmt"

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
		{Num: int(tabSwapBTC), Label: "Bitcoin"},
		{Num: int(tabAI), Label: "AI Agents"},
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

// activeTabView returns the View of whichever tab is currently selected.
func (m Model) activeTabView() string {
	switch m.activeTab {
	case tabAI:
		return m.aiView()
	case tabAlerts:
		return m.alerts.View()
	case tabSettings:
		return m.settings.WithContext(m.walletContext()).View()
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
		reason := "Unsaved changes will be lost."
		if m.mode == modeAlertForm {
			reason = "This price alert has not been saved.\nExisting alerts will keep running."
		}
		return m.dialog("Discard changes and quit?", reason+"\n\n> [Esc] Keep editing    [y] Discard and quit")
	}
	if m.switching {
		return m.dialog("Switching network...", theme.Loading("Please wait"))
	}
	if m.saving {
		return m.dialog("Updating wallets...", theme.Loading("Please wait"))
	}
	if m.mode >= modeSetup {
		return m.dialogContent()
	}
	if m.mode == modeImport {
		return m.imp.View()
	}
	if m.mode == modeSwap {
		return m.header() + "\n" + m.swap.View() + "\n" + theme.Dim().Render(" [Esc] Back    [Ctrl+C] Quit")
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
	if m.mode == modeConfirmCreate {
		return m.dialog("Start a private backup", "1   Stop screen sharing. Find a private space.\n2   Write down all 12 words in order.\n3   Confirm two words to save your new wallet.\n\nAnyone with these words controls this wallet.\nYour password alone cannot restore it.\n\n[Esc] Cancel    [y] Show recovery words")
	}
	if m.mode == modeConfirmDelete && m.current != nil {
		return m.dialog("Remove this wallet from this device?", m.current.Address+"\n\nYou need a backup to restore it.\n\n[Esc] Cancel    [y] Remove")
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
	body := m.workspace()
	status := m.renderStatusBar()

	if errLine == "" {
		errLine = theme.Dim().Render(m.actions())
	}
	return lipgloss.JoinVertical(lipgloss.Left, body, lipgloss.NewStyle().MaxWidth(m.width).MaxHeight(1).Render(errLine), status)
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

func (m Model) actions() string {
	if m.activeTab == tabTokens && m.current == nil {
		return " [c] Create wallet    [i] Import    [5] Connect AI    [h] History"
	}
	if m.focus == focusLeft {
		return " [c] Create  [i] Import  [b] Backup  [d] Delete  [Enter] Address  [h] History"
	}
	switch m.activeTab {
	case tabAlerts:
		return " R Register   a New alert   t Telegram   r Refresh"
	case tabAI:
		return " [c] Copy   [t] Test   [p] Prompts   [v] Permissions   [b] Sessions"
	case tabSettings:
		return " Enter Select   f Set default   p Data location"
	case tabSwapBTC:
		return " Quotes only. No Bitcoin will be sent."
	}
	return " [s] Swap   [r] Refresh   [a] Alert   [Enter] Market   [h] History"
}

func (m Model) renderStatusBar() string {
	hint := " [Tab] Focus  [↑↓] Move  [Esc] Back  [Ctrl+P] Commands  [?] Help  [^C] Quit"
	if m.width < 76 {
		hint = " [Tab] Focus  [^P] Commands  [?] Help  [^C] Quit"
	}
	return theme.Dim().MaxWidth(m.width).Render(hint)
}
