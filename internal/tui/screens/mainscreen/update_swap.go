package mainscreen

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/applog"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/importoverlay"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/swapoverlay"
)

// handleSwapMsg handles import / swap overlay requests plus quote, safety, and
// execution results. handled=false for any other message.
func (m Model) handleSwapMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case importoverlay.CancelMsg:
		m.imp = importoverlay.New()
		m.mode = modeNormal
		return m, nil, true
	case importoverlay.SubmitMsg:
		next, cmd := m.onImportSubmit(msg)
		return next, cmd, true
	case swapoverlay.CancelMsg:
		m.swapRequest++
		m.mode = modeNormal
		return m, nil, true
	case swapoverlay.QuoteRequestMsg:
		next, cmd := m.onSwapQuoteRequest(msg)
		return next, cmd, true
	case swapoverlay.ExecuteRequestMsg:
		next, cmd := m.onSwapExecuteRequest(msg)
		return next, cmd, true
	case swapQuoteMsg:
		next, cmd := m.onSwapQuoteResult(msg)
		return next, cmd, true
	case safetyMsg:
		if msg.id != m.swapRequest || m.mode != modeSwap || !m.swap.Previewing() {
			return m, nil, true
		}
		m.swap, _ = m.swap.Update(swapoverlay.SafetyResultMsg{Report: msg.report})
		return m, nil, true
	case swapExecMsg:
		next, cmd := m.onSwapExecResult(msg)
		return next, cmd, true
	}
	return m, nil, false
}

func (m Model) onImportSubmit(msg importoverlay.SubmitMsg) (Model, tea.Cmd) {
	if msg.Phrase == "" {
		m.imp.SetErr("Enter your recovery words.")
		return m, nil
	}
	m.saving = true
	return m, importCmd(m.svc, msg.Phrase)
}

func (m Model) onSwapQuoteRequest(msg swapoverlay.QuoteRequestMsg) (Model, tea.Cmd) {
	if m.current == nil {
		return m, nil
	}
	if msg.ID != m.swapRequest || m.mode != modeSwap || !m.swap.Previewing() || m.flowSvc == nil {
		return m, nil
	}
	return m, m.quoteCmds(msg.From, msg.To, msg.USDAmount, msg.TokenAmount)
}

func (m Model) onSwapExecuteRequest(msg swapoverlay.ExecuteRequestMsg) (Model, tea.Cmd) {
	if m.current == nil {
		return m, nil
	}
	applog.Tracef("mainscreen — executing swap %s → %s $%s for %s",
		msg.From.Symbol, msg.To.Symbol, msg.USDAmount, m.current.Address)
	if m.mode != modeSwap || !m.swap.Executing() || m.updates != nil || m.flowSvc == nil {
		return m, nil
	}
	m.updates = make(chan swap.Progress, 8)
	return m, executeSwapCmd(m.flowSvc, m.current.PrivateKey, msg.Reviewed, m.updates)
}

func (m Model) onSwapQuoteResult(msg swapQuoteMsg) (Model, tea.Cmd) {
	if msg.id != m.swapRequest || m.mode != modeSwap || !m.swap.Previewing() {
		return m, nil
	}
	if msg.err != nil {
		var ne net.Error
		if errors.As(msg.err, &ne) {
			msg.err = errors.New("check your connection and retry")
		} else if strings.Contains(msg.err.Error(), "liquidity") {
			msg.err = errors.New("no trading route found. Try another token")
		} else {
			msg.err = errors.New("check the amount, token and network")
		}
	}
	pending := msg.err == nil && safety.ShouldCheck(chain.Get(m.chainKey), msg.quote.ToToken)
	m.swap, _ = m.swap.Update(swapoverlay.QuoteResultMsg{Quote: msg.quote, Err: msg.err, SafetyPending: pending})
	if pending {
		svc, key := m.safetySvc, m.chainKey
		return m, func() tea.Msg {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			return safetyMsg{id: msg.id, report: svc.Check(ctx, key, msg.quote.ToToken.Address)}
		}
	}
	return m, nil
}

func (m Model) onSwapExecResult(msg swapExecMsg) (Model, tea.Cmd) {
	applog.Infof("swap result success=%v tx=%s err=%s", msg.result.Success, msg.result.TxHash, msg.result.Err)
	m.drainProgress()
	m.updates = nil
	m.swap, _ = m.swap.Update(swapoverlay.ExecutionResultMsg{Result: msg.result})
	// On success, drop the stale cache AND refetch so the swapped-in token
	// shows up without the user pressing 'r'.
	if msg.result.Success && m.current != nil {
		delete(m.balanceCache, m.current.Address)
		refresh := m.balancesCmdForCurrent()
		return m, refresh
	}
	return m, nil
}
