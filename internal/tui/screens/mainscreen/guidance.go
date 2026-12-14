package mainscreen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/FernandoPazCavalcante/lazyswap/internal/mcp"
	"github.com/FernandoPazCavalcante/lazyswap/internal/paths"
	"github.com/FernandoPazCavalcante/lazyswap/internal/settings"
	settingspanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/settings"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

type serverChecked bool

func (m Model) extraMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch v := msg.(type) {
	case serverChecked:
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
			if k.X < m.width/3 {
				m.focus = focusLeft
			}
			m.applyFocusStyles()
		}
	}
	return m, nil
}

func (m Model) shortcuts(k tea.KeyMsg) (Model, tea.Cmd, bool) {
	switch k.String() {
	case "?":
		m.mode = modeHelp
		return m, nil, true
	case "q":
		n, c := m.quitKey(tea.KeyMsg{Type: tea.KeyCtrlC})
		return n, c, true
	case "enter":
		if m.focus == focusLeft && m.current != nil {
			m.mode = modeWalletQR
			m.walletCopyStatus = ""
			return m, nil, true
		}
	case "esc":
		if m.focus == focusRight && m.activeTab != tabSwapBTC {
			m.focus = focusLeft
			m.applyFocusStyles()
			return m, nil, true
		}
	}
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
	box := theme.Border(true).Width(min(68, m.width-2)).Padding(1, 2).Render(theme.Text().Bold(true).Render(title) + "\n\n" + body)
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
	const nav = "\n\nUp/Down Choose    Enter Continue    Esc Back"
	switch m.mode {
	case modeSetup:
		return m.dialog("Your password is ready   /   Set up your wallet",
			"Use test wallets only. Keep recovery words offline.\n\n"+menu(m.choice, "Create a new wallet and back up 12 words", "Import with recovery words", "Connect Claude Code or Codex", "Explore first")+nav)
	case modeBackup:
		return m.dialog("Backup & export   /   "+shortAddr(m.current.Address), menu(m.choice, "Show recovery words", "Export an encrypted wallet file")+"\n\nNever share your passwords or recovery words."+nav)
	case modeReset:
		return m.dialog("Reset preferences?", "Restore network and price tolerance defaults.\nClear the default wallet selection.\nWallets and alerts will be kept.\n\ny Reset    Esc Cancel")
	case modeExport:
		return m.dialog("Export encrypted backup", m.export.body())
	case modeAlertForm:
		return m.dialog("Create a price alert", m.alert.body())
	default:
		return m.dialog("Keyboard help", "1 Tokens   2 Alerts   3 Settings\n4 Bitcoin quotes   5 Connect AI\nTab Switch panel   Up/Down or j/k Move\nc Create   i Import   b Backup or export\nd Remove wallet (Wallets only)   y Copy address\ns Swap   r Refresh   a Price alert\nAlerts never sell tokens. Stop loss unavailable.\nEsc Close help   Ctrl+C Quit")
	}
}

func (m Model) dialogUpdate(msg tea.Msg) (Model, tea.Cmd) {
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
	}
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
			return m.openBackupOverlay()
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

func (m Model) aiView() string {
	selected, def := "none", "not set"
	if m.current != nil {
		selected = shortAddr(m.current.Address)
	}
	if m.defaultWallet != "" {
		def = shortAddr(m.defaultWallet)
		if !slices.ContainsFunc(m.wallets, func(w wallet.Wallet) bool { return strings.EqualFold(w.Address, m.defaultWallet) }) {
			def += " (missing - choose with 3 then f)"
		}
	}
	context := fmt.Sprintf("\n\nNetwork   %s\nSelected  %s\nDefault   %s", m.chainKey, selected, def)
	body := menu(m.aiChoice, mcp.Assistants...) + context + "\n\nCan read addresses, balances, quotes and settings.\nCannot trade or change settings.\n\nRun in a separate terminal:\n" + mcp.ConnectCommand(m.aiChoice) + "\n\nCheck registration in your AI client.\nAsk it to run get_settings and get_wallets.\nNever share passwords or recovery words."
	if m.aiChoice == 2 {
		body = strings.Replace(body, "Run in a separate terminal:", "Use this as the client's server command:", 1)
	}
	if m.height < 24 || m.rightWidth() < 54 {
		body = menu(m.aiChoice, mcp.Assistants...) + "\nRead-only access to addresses and quotes.\nNo trading or settings changes.\n" + mcp.ConnectCommand(m.aiChoice) + "\nCheck get_settings in the client.\nNever share passwords or recovery words."
	}
	return theme.Border(m.focus == focusRight).Width(m.rightWidth()-2).Height(m.height-5).Padding(0, 1).Render(body)
}

func (m Model) aiUpdate(msg tea.Msg) (Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	m.errMsg, m.notice = "", ""
	switch k.String() {
	case "up", "k":
		m.aiChoice = max(0, m.aiChoice-1)
	case "down", "j":
		m.aiChoice = min(2, m.aiChoice+1)
	case "t":
		m.notice = "Testing local server..."
		return m, func() tea.Msg { return serverChecked(mcp.CheckLocal()) }
	case "c", "enter":
		if clipboard.WriteAll(mcp.ConnectCommand(m.aiChoice)) != nil {
			m.errMsg = "Copy unavailable. Run lazyswap help ai in a separate terminal."
		} else {
			m.notice = fmt.Sprintf("Copied command for %s", mcp.Assistants[m.aiChoice])
		}
	}
	return m, nil
}

func (m Model) dirty() bool {
	return m.capturingInput() || m.mode == modeImport && m.imp.Value() != "" || m.mode == modeSeed || m.mode == modeSwap && m.swap.Dirty() || m.mode == modeExport && m.export.step != 4 || m.mode == modeAlertForm
}
