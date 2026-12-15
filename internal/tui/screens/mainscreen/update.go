package mainscreen

import (
	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
)

// ─── Update ──────────────────────────────────────────────────────────────────

// Update dispatches in a fixed order: app-level messages (service results and
// panel requests) first, then mode-specific handling (overlays and
// confirmations), then normal-mode key bindings, and finally routing to the
// focused panel.
func (m Model) dispatch(msg tea.Msg) (Model, tea.Cmd) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		m.SetSize(ws.Width, ws.Height)
		return m, nil
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		if m.confirmQuit || key.Type == tea.KeyCtrlC {
			return m.quitKey(key)
		}
		if m.saving || m.switching || m.sizeWarning() != "" {
			return m, nil
		}
	}
	if mouse, ok := msg.(tea.MouseMsg); ok {
		return m.mouse(mouse)
	}
	if next, cmd, handled := m.extraMsg(msg); handled {
		return next, cmd
	}
	if next, cmd, handled := m.handleAppMsg(msg); handled {
		return next, cmd
	}
	// Mode-specific dispatch.
	if next, cmd, handled := m.handleModeMsg(msg); handled {
		return next, cmd
	}
	// Normal mode key bindings.
	if k, ok := msg.(tea.KeyMsg); ok {
		if next, cmd, handled := m.handleNormalKey(k); handled {
			return next, cmd
		}
	}
	// Route to the focused panel.
	if m.focus == focusRight {
		return m.routeToActiveTab(msg)
	}
	return m.walletInput(msg)
}

func (m Model) walletInput(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	m.panel, cmd = m.panel.Update(msg)
	// Selection and subsequent wallet actions must use the same address,
	// even when keystrokes arrive before an async command completes.
	if selected := m.panel.Selected(); selected != nil && (m.current == nil || selected.Address != m.current.Address) {
		m.setCurrentWallet(selected)
		refresh := m.balancesCmdForCurrent()
		return m, tea.Batch(cmd, refresh)
	}
	return m, cmd
}

// handleAppMsg tries each message group in turn. handled=false means the
// message is not an app-level one and falls through to mode / key handling.
func (m Model) handleAppMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	if next, cmd, handled := m.handleWalletMsg(msg); handled {
		return next, cmd, true
	}
	if next, cmd, handled := m.handleSwapMsg(msg); handled {
		return next, cmd, true
	}
	if next, cmd, handled := m.handleSwapBTCMsg(msg); handled {
		return next, cmd, true
	}
	if next, cmd, handled := m.handleAlertsMsg(msg); handled {
		return next, cmd, true
	}
	return m.handleSettingsMsg(msg)
}

// handleModeMsg gives the active overlay / confirmation mode first claim on a
// message. Normal mode returns handled=false so keys fall through.
func (m Model) handleModeMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	if m.mode >= modeSetup {
		next, cmd := m.dialogUpdate(msg)
		return next, cmd, true
	}
	switch m.mode {
	case modeImport:
		var cmd tea.Cmd
		m.imp, cmd = m.imp.Update(msg)
		return m, cmd, true
	case modeSwap:
		var cmd tea.Cmd
		m.swap, cmd = m.swap.Update(msg)
		m.swapRequest = m.swap.RequestID()
		return m, cmd, true
	case modeSeed:
		var cmd tea.Cmd
		m.seed, cmd = m.seed.Update(msg)
		return m, cmd, true
	case modeConfirmCreate:
		next, cmd := m.updateConfirmCreate(msg)
		return next, cmd, true
	case modeConfirmDelete:
		next, cmd := m.updateConfirmDelete(msg)
		return next, cmd, true
	case modeWalletQR:
		next, cmd := m.updateWalletQR(msg)
		return next, cmd, true
	}
	return m, nil, false
}

func (m Model) updateConfirmCreate(msg tea.Msg) (Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		if k.String() == "y" || k.String() == "Y" {
			return m.openBackupOverlay()
		}
		m.mode = modeNormal
	}
	return m, nil
}

func (m Model) updateConfirmDelete(msg tea.Msg) (Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		if k.String() == "y" || k.String() == "Y" {
			if m.current == nil {
				m.mode = modeNormal
				return m, nil
			}
			m.saving = true
			return m, deleteCmd(m.svc, m.current.ID)
		}
		m.mode = modeNormal
	}
	return m, nil
}

func (m Model) updateWalletQR(msg tea.Msg) (Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "c", "y":
			if m.current != nil {
				if err := clipboard.WriteAll(m.current.Address); err != nil {
					m.walletCopyStatus = "Copy unavailable. Select the address above."
				} else {
					m.walletCopyStatus = "address copied to clipboard"
				}
			}
		case "esc", "q", "enter":
			m.mode = modeNormal
			m.walletCopyStatus = ""
		}
	}
	return m, nil
}

// routeToActiveTab forwards a message to the currently selected right-panel tab.
func (m Model) routeToActiveTab(msg tea.Msg) (Model, tea.Cmd) {
	switch m.activeTab {
	case tabAI:
		return m.aiUpdate(msg)
	case tabAlerts:
		var cmd tea.Cmd
		m.alerts, cmd = m.alerts.Update(msg)
		return m, cmd
	case tabSettings:
		var cmd tea.Cmd
		m.settings, cmd = m.settings.Update(msg)
		return m, cmd
	case tabSwapBTC:
		var cmd tea.Cmd
		m.swapbtc, cmd = m.swapbtc.Update(msg)
		return m, cmd
	default:
		var cmd tea.Cmd
		m.tokens, cmd = m.tokens.Update(msg)
		return m, cmd
	}
}
