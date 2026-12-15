package mainscreen

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/applog"
	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
	settingspanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/settings"
	swapbtcpanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/swapbtc"
)

// handleSwapBTCMsg handles Swap BTC tab requests and provider results.
// handled=false for any other message.
func (m Model) handleSwapBTCMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case swapbtcpanel.QuoteRequestMsg:
		if m.current == nil {
			return m, nil, true
		}
		var cmds []tea.Cmd
		for _, p := range m.btcProviders {
			cmds = append(cmds, btcQuoteCmd(p, m.flowSvc, msg, m.current.Address, m.slippage))
		}
		return m, tea.Batch(cmds...), true
	case swapbtcpanel.ExecuteRequestMsg:
		if m.current == nil || !m.swapbtc.IsExecuting(msg.ID) {
			return m, nil, true
		}
		for _, p := range m.btcProviders {
			if p.ID == msg.Provider && p.Execute != nil {
				applog.Tracef("mainscreen — executing BTC swap via %s for %s", p.ID, m.current.Address)
				return m, btcExecuteCmd(p, m.flowSvc, m.current.PrivateKey, msg), true
			}
		}
		m.swapbtc, _ = m.swapbtc.Update(swapbtcpanel.ExecutionResultMsg{
			ID: msg.ID, Result: swap.FlowResult{Err: "swap provider not configured"},
		})
		return m, nil, true
	case swapbtcpanel.QuoteResultMsg, swapbtcpanel.ExecutionResultMsg, swapbtcpanel.TickMsg:
		next, cmd := m.onSwapBTCResult(msg)
		return next, cmd, true
	}
	return m, nil, false
}

// onSwapBTCResult forwards parent → panel results + countdown ticks to the
// Swap BTC tab even when it isn't focused, so an in-flight quote/swap finishes
// cleanly.
func (m Model) onSwapBTCResult(msg tea.Msg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	m.swapbtc, cmd = m.swapbtc.Update(msg)
	if r, ok := msg.(swapbtcpanel.ExecutionResultMsg); ok && r.Result.Success && m.current != nil {
		delete(m.balanceCache, m.current.Address)
		return m, tea.Batch(cmd, m.balancesCmdForCurrent())
	}
	return m, cmd
}

// handleSettingsMsg handles settings-tab requests and the chain-switch result.
// handled=false for any other message.
func (m Model) handleSettingsMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case settingspanel.ShowWalletMsg:
		if m.current == nil {
			m.errMsg = "no wallet selected"
			return m, nil, true
		}
		m.mode = modeWalletQR
		m.walletCopyStatus = ""
		return m, nil, true
	case settingspanel.SlippageChangedMsg:
		m.slippage = msg.Value
		m.settings.SetSlippage(msg.Value)
		m.persistSlippage(msg.Value)
		return m, nil, true
	case settingspanel.NetworkChangeMsg:
		next, cmd := m.onNetworkChange(msg)
		return next, cmd, true
	case chainSwitchedMsg:
		next, cmd := m.onChainSwitched(msg)
		return next, cmd, true
	}
	return m, nil, false
}

func (m Model) onNetworkChange(msg settingspanel.NetworkChangeMsg) (Model, tea.Cmd) {
	if m.balSvc == nil {
		// No RPC services in this session (e.g. tests) — just record it.
		c := chain.Get(msg.ChainKey)
		m.chainKey = msg.ChainKey
		m.settings.SetNetwork(msg.ChainKey, c.Name)
		m.swapbtc.Reset()
		m.swapbtc.SetNetwork(c.Name)
		m.persistChain(msg.ChainKey)
		return m, nil
	}
	m.switching = true
	return m, switchChainCmd(msg.ChainKey)
}

func (m Model) onChainSwitched(msg chainSwitchedMsg) (Model, tea.Cmd) {
	m.switching = false
	if msg.err != nil {
		m.errMsg = "network switch: " + msg.err.Error()
		return m, nil
	}
	if m.balSvc != nil {
		m.balSvc.Close()
	}
	if m.flowSvc != nil {
		m.flowSvc.Close()
	}
	m.chainKey = msg.chainKey
	m.balSvc = msg.balSvc
	m.flowSvc = msg.flowSvc
	c := chain.Get(msg.chainKey)
	m.settings.SetNetwork(msg.chainKey, c.Name)
	m.swapbtc.Reset()
	m.swapbtc.SetNetwork(c.Name)
	m.errMsg = ""
	m.persistChain(msg.chainKey)
	m.balanceCache = make(map[string][]balance.TokenBalance)
	clear(m.balanceErr)
	clear(m.balanceAt)
	refresh := m.balancesCmdForCurrent()
	return m, refresh
}
