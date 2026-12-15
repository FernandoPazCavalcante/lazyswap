package mainscreen

import (
	"strconv"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/importoverlay"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/swapoverlay"
)

// handleNormalKey handles the normal-mode key bindings. handled=false lets the
// key fall through to the focused panel.
func (m Model) handleNormalKey(k tea.KeyMsg) (Model, tea.Cmd, bool) {
	// When the active tab is editing a text field, keys go straight to it
	// before any global shortcut runs — otherwise letters like the 'c' in a
	// bech32 BTC address would be swallowed by create/delete/import/swap.
	m.notice = ""
	if m.focus == focusRight && m.activeTab == tabAlerts && m.alerts.Confirming() {
		next, cmd := m.routeToActiveTab(k)
		return next, cmd, true
	}
	if m.focus == focusRight && m.capturingInput() {
		next, cmd := m.routeToActiveTab(k)
		return next, cmd, true
	}
	if m.focus == focusRight && m.activeTab == tabSwapBTC && m.swapbtc.ShowingQuotes() {
		switch k.String() {
		case "r", "y":
			next, cmd := m.routeToActiveTab(k)
			return next, cmd, true
		}
	}
	if next, cmd, handled := m.handleTabSwitchKey(k); handled {
		return next, cmd, true
	}
	if next, cmd, handled := m.shortcuts(k); handled {
		return next, cmd, true
	}
	if next, cmd, handled := m.handleWalletKey(k); handled {
		return next, cmd, true
	}
	return m.actionKey(k)
}

func (m Model) actionKey(k tea.KeyMsg) (Model, tea.Cmd, bool) {
	switch k.String() {
	case "r":
		if m.activeTab == tabAlerts && m.focus == focusRight {
			refresh := m.alertsRefreshCmd()
			return m, refresh, true
		}
		m.errMsg = ""
		refresh := m.loadBalances(true)
		return m, refresh, true
	case "a":
		if m.activeTab == tabTokens {
			next, cmd := m.addSelectedTokenToAlerts()
			return next, cmd, true
		}
		return m, nil, false
	case "y":
		next, cmd := m.copyCurrentAddress()
		return next, cmd, true
	case "tab":
		if m.focus == focusLeft {
			m.focus = focusRight
		} else {
			m.activeTab = tabTokens
			m.focus = focusLeft
		}
		m.applyFocusStyles()
		return m, nil, true
	}
	return m, nil, false
}

// handleWalletKey handles the wallet shortcuts that open a confirmation or
// an overlay: create, delete, import, backup and swap.
func (m Model) handleWalletKey(k tea.KeyMsg) (Model, tea.Cmd, bool) {
	switch k.String() {
	case "c":
		m.mode = modeConfirmCreate
		return m, nil, true
	case "d":
		if m.current != nil && m.focus == focusLeft {
			m.mode = modeConfirmDelete
		}
		return m, nil, true
	case "i":
		next, cmd := m.openImportOverlay()
		return next, cmd, true
	case "b":
		if m.current != nil {
			m.mode = modeBackup
			m.choice = 0
		}
		return m, nil, true
	case "s":
		next, cmd := m.openSwapOverlay()
		return next, cmd, true
	}
	return m, nil, false
}

// handleTabSwitchKey switches right-panel tabs on number keys, unless the
// active tab is currently capturing text input (then the digit is a literal
// char).
func (m Model) handleTabSwitchKey(k tea.KeyMsg) (Model, tea.Cmd, bool) {
	if m.capturingInput() {
		return m, nil, false
	}
	n, err := strconv.Atoi(k.String())
	if err != nil || !m.tabExists(n) {
		return m, nil, false
	}
	m.errMsg = ""
	m.notice = ""
	m.activeTab = tab(n)
	m.focus = focusRight
	m.applyFocusStyles()
	refresh := m.onTabActivated()
	return m, refresh, true
}

func (m Model) openImportOverlay() (Model, tea.Cmd) {
	m.imp = importoverlay.New()
	m.imp.SetSize(m.width, m.height)
	m.mode = modeImport
	return m, m.imp.Init()
}

func (m Model) openSwapOverlay() (Model, tea.Cmd) {
	if m.current == nil || m.flowSvc == nil || m.balSvc == nil || m.switching {
		m.errMsg = "Select a wallet and wait for the network before swapping."
		return m, nil
	}
	cached, ok := m.balanceCache[m.current.Address]
	if !ok || len(cached) == 0 || m.balanceErr[m.current.Address] || m.tokens.Loading() {
		m.errMsg = "Balances unavailable. Press r to refresh before swapping."
		return m, nil
	}
	m.errMsg = ""
	m.swap = swapoverlay.New(cached, m.balSvc.Chain())
	if t := m.tokens.Selected(); t != nil {
		m.swap.SelectSource(t.Address)
	}
	m.swap.StartAfter(m.swapRequest)
	m.swap.SetContext(m.current.Address, m.chainName(), m.chainKey)
	m.swap.SetSize(m.width, m.height-3)
	m.mode = modeSwap
	return m, m.swap.Init()
}

func (m Model) copyCurrentAddress() (Model, tea.Cmd) {
	if m.current == nil {
		return m, nil
	}
	if err := clipboard.WriteAll(m.current.Address); err != nil {
		m.errMsg = "Copy unavailable. Press Enter in Wallets for the full address."
		m.notice = ""
	} else {
		m.errMsg = ""
		m.notice = "copied " + shortAddr(m.current.Address)
	}
	return m, nil
}
