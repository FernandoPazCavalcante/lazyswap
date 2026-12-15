package mainscreen

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/FernandoPazCavalcante/lazyswap/internal/paths"
	"github.com/FernandoPazCavalcante/lazyswap/internal/settings"
	settingspanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/settings"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
)

type serverChecked bool

func (m Model) extraMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch v := msg.(type) {
	case serverChecked:
		m.testing = false
		m.tested = true
		m.ready = bool(v)
		m.notice = "Local server check failed. Check your installation."
		if v {
			m.notice = "Local server OK. Check registration in your AI client."
		}
		return m, nil, true
	case exported:
		m.export.busy = false
		if v.err != nil {
			m.export = retryExport(m.export, v.err)
		} else {
			m.export.step = 4
		}
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) quitKey(k tea.KeyMsg) (Model, tea.Cmd) {
	if m.saving || m.export.busy || m.mode == modeSeed && m.seed.Step() == "done" || m.swap.Executing() {
		return m, nil
	}
	if m.confirmQuit {
		if k.String() == "y" || k.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		m.confirmQuit = false
		return m, nil
	}
	if m.dirty() {
		m.confirmQuit = true
		return m, nil
	}
	return m, tea.Quit
}

func (m Model) mouse(k tea.MouseMsg) (Model, tea.Cmd) {
	if m.sizeWarning() != "" || m.mode != modeNormal || m.capturingInput() || m.confirmQuit || m.switching {
		return m, nil
	}
	switch k.Button {
	case tea.MouseButtonWheelUp:
		return m.Update(tea.KeyMsg{Type: tea.KeyUp})
	case tea.MouseButtonWheelDown:
		return m.Update(tea.KeyMsg{Type: tea.KeyDown})
	case tea.MouseButtonLeft:
		if k.Action == tea.MouseActionPress && m.width >= 80 {
			m.focus = focusRight
			if k.X < m.width/3 && m.activeTab == tabTokens {
				m.focus = focusLeft
			}
			m.applyFocusStyles()
		}
	}
	return m, nil
}

func (m Model) shortcuts(k tea.KeyMsg) (Model, tea.Cmd, bool) {
	switch k.String() {
	case "ctrl+p":
		m.mode = modePalette
		m.query = ""
		m.cursor = 0
		return m, nil, true
	case "h":
		m.mode = modeHistory
		m.filter = 0
		m.cursor = 0
		return m, nil, true
	case "?":
		m.mode = modeHelp
		return m, nil, true
	case "q":
		n, c := m.quitKey(tea.KeyMsg{Type: tea.KeyCtrlC})
		return n, c, true
	case "enter":
		if m.focus == focusRight && m.activeTab == tabTokens {
			next, cmd := m.openMarket()
			return next, cmd, true
		}
		if m.focus == focusLeft && m.current != nil {
			m.mode = modeWalletQR
			m.walletCopyStatus = ""
			return m, nil, true
		}
	case "esc":
		if m.focus == focusRight && (m.activeTab != tabSwapBTC || m.swapbtc.AtStart()) {
			m.activeTab = tabTokens
			m.focus = focusLeft
			m.applyFocusStyles()
			return m, nil, true
		}
	}
	return m.tabShortcut(k)
}
func (m Model) tabShortcut(k tea.KeyMsg) (Model, tea.Cmd, bool) {
	if m.focus != focusRight {
		return m, nil, false
	}
	if m.activeTab == tabAI && k.String() != "tab" {
		next, cmd := m.aiUpdate(k)
		return next, cmd, true
	}
	if m.activeTab == tabSettings {
		return m.preferenceShortcut(k.String())
	}
	if m.activeTab == tabAlerts && k.String() == "a" {
		return m.newAlert(nil), nil, true
	}
	return m, nil, false
}

func (m Model) preferenceShortcut(key string) (Model, tea.Cmd, bool) {
	switch key {
	case "f":
		if m.current == nil {
			m.errMsg = "Select a wallet first."
		} else if settings.SetDefaultWallet(m.dao, m.current.Address) != nil {
			m.errMsg = "Could not save your preference."
		} else {
			m.defaultWallet = m.current.Address
			m.panel.MarkDefault(m.defaultWallet)
			m.errMsg = ""
			m.notice = "Default wallet saved: " + shortAddr(m.defaultWallet)
		}
	case "p":
		m.errMsg = ""
		m.notice = "Wallet data: " + paths.DataDir()
	case "X":
		m.mode = modeReset
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m Model) dialog(title, body string) string {
	w := min(76, m.width)
	h := min(m.height, 4+lipgloss.Height(lipgloss.NewStyle().Width(w-4).Render(body)))
	box := theme.Box(w, h, title, "\n"+body, true)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, box)
}

func menu(choice int, labels ...string) string {
	rows := make([]string, len(labels))
	for i, s := range labels {
		rows[i] = "  " + s
		if i == choice {
			rows[i] = theme.SelectedRow().Render("> " + s)
		}
	}
	return strings.Join(rows, "\n")
}

func (m Model) dialogContent() string {
	if m.mode >= modePalette {
		return m.toolView()
	}
	const nav = "\n\nUp/Down Choose    Enter Continue    Esc Back"
	switch m.mode {
	case modeSetup:
		return m.dialog("03 / 03   Password saved   /   Choose how to start",
			"Use test wallets only. Keep recovery words offline.\n\n"+menu(m.choice, "[c] Create a new wallet and back up 12 words", "[i] Import with recovery words", "[5] Connect Claude Code or Codex", "[e] Explore first")+nav)
	case modeBackup:
		return m.dialog("Backup & export   /   "+shortAddr(m.current.Address), menu(m.choice, "Show recovery words", "Export an encrypted wallet file")+"\n\nNever share your passwords or recovery words."+nav)
	case modeReset:
		return m.dialog("Reset preferences?", "Restore network and price tolerance defaults.\nClear the default wallet selection.\nWallets and alerts will be kept.\n\ny Reset    Esc Cancel")
	case modeExport:
		return m.dialog("Export encrypted backup", m.export.body())
	case modeAlertForm:
		return m.dialog("Create a price alert", m.alert.body())
	default:
		return m.dialog("Keyboard help", "1 Tokens   2 Alerts   3 Settings\n4 Bitcoin quotes   5 Connect AI\nTab Switch panel   Up/Down or j/k Move\nc Create   i Import   b Backup or export\nd Remove wallet (Wallets only)   y Copy address\ns Swap   r Refresh   a Price alert\nEnter Market (Tokens)   h Session history\nCtrl+P Search commands   AI: p Prompts   v Permissions\nAI: b Sessions   t Test server   c Copy command\nSwap: u Units   x Reverse   Alt+1..4 Balance presets\nAlerts never sell tokens. Stop loss unavailable.\nEsc Close help   Ctrl+C Quit")
	}
}

func (m Model) dialogUpdate(msg tea.Msg) (Model, tea.Cmd) {
	if m.mode >= modePalette {
		return m.toolKey(msg)
	}
	if m.mode == modeExport {
		return m.exportUpdate(msg)
	}
	if m.mode == modeAlertForm {
		return m.alertUpdate(msg)
	}
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	if k.Type == tea.KeyEsc || m.mode == modeHelp {
		m.mode = modeNormal
		return m, nil
	}
	if m.mode == modeReset {
		return m.reset(k)
	}
	return m.menuKey(k)
}

func (m Model) menuKey(k tea.KeyMsg) (Model, tea.Cmd) {
	last := 1
	if m.mode == modeSetup {
		last = 3
		switch k.String() {
		case "5":
			m.choice = 2
			k = tea.KeyMsg{Type: tea.KeyEnter}
		case "e":
			m.mode = modeNormal
			return m, nil
		}
	}
	return m.choose(k, last)
}
func (m Model) choose(k tea.KeyMsg, last int) (Model, tea.Cmd) {
	switch k.String() {
	case "up", "k":
		m.choice = max(0, m.choice-1)
	case "down", "j":
		m.choice = min(last, m.choice+1)
	case "c", "i", "enter":
		if m.mode == modeBackup {
			if m.choice == 0 {
				return m.openRevealOverlay()
			}
			return m.startExport()
		}
		if k.String() == "i" || k.Type == tea.KeyEnter && m.choice == 1 {
			return m.openImportOverlay()
		}
		if m.choice == 2 && k.Type == tea.KeyEnter {
			m.mode = modeNormal
			m.activeTab = tabAI
			m.focus = focusRight
			m.applyFocusStyles()
			return m, nil
		}
		if k.String() == "c" || m.choice == 0 {
			m.mode = modeConfirmCreate
			return m, nil
		}
		m.mode = modeNormal
	}
	return m, nil
}

func (m Model) reset(k tea.KeyMsg) (Model, tea.Cmd) {
	m.mode = modeNormal
	if k.String() != "y" {
		return m, nil
	}
	if m.dao.ResetPreferences() != nil {
		m.errMsg = "Reset failed. Check your data folder."
		return m, nil
	}
	st := settings.Defaults()
	m.slippage = st.Slippage
	m.settings.SetSlippage(st.Slippage)
	m.defaultWallet = ""
	m.panel.MarkDefault("")
	m.notice = "Preferences reset. Wallets and alerts kept."
	return m.onNetworkChange(settingspanel.NetworkChangeMsg{ChainKey: st.ChainKey})
}

func (m Model) dirty() bool {
	return m.capturingInput() || m.mode == modeImport && m.imp.Value() != "" || m.mode == modeSeed || m.mode == modeSwap && m.swap.Dirty() || m.mode == modeExport && m.export.step != 4 || m.mode == modeAlertForm
}
