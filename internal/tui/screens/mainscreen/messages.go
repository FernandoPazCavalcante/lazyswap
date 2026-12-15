package mainscreen

import (
	"context"
	"fmt"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
	swapbtcpanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/swapbtc"
	walletpkg "github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

// ─── Messages ────────────────────────────────────────────────────────────────

type walletsRefreshedMsg struct {
	wallets []walletpkg.Wallet
	err     error
}
type createdMsg struct {
	w   *walletpkg.Wallet
	err error
}
type importedMsg struct {
	w   *walletpkg.Wallet
	err error
}
type deletedMsg struct{ err error }
type balancesFetchedMsg struct {
	request       uint64
	chain         string
	walletAddress string
	balances      []balance.TokenBalance
	err           error
}
type swapQuoteMsg struct {
	id    uint64
	quote swap.FlowQuote
	err   error
}
type safetyMsg struct {
	id     uint64
	report safety.Report
}
type swapExecMsg struct{ result swap.FlowResult }

// chainSwitchedMsg reports the result of re-dialing services for a new chain.
type chainSwitchedMsg struct {
	chainKey string
	balSvc   *balance.Service
	flowSvc  *swap.Flow
	err      error
}

func refreshWalletsCmd(svc *walletpkg.Service) tea.Cmd {
	return func() tea.Msg {
		ws, err := svc.FetchAll()
		return walletsRefreshedMsg{wallets: ws, err: err}
	}
}

// saveConfirmedCmd persists a generated phrase once the user has confirmed
// the backup. Until then nothing is written, so an abandoned backup leaves no
// wallet the user could fund and then lose.
func saveConfirmedCmd(svc *walletpkg.Service, phrase string) tea.Cmd {
	return func() tea.Msg {
		w, err := svc.Import(phrase)
		return createdMsg{w: w, err: err}
	}
}

func importCmd(svc *walletpkg.Service, phrase string) tea.Cmd {
	return func() tea.Msg {
		w, err := svc.Import(phrase)
		return importedMsg{w: w, err: err}
	}
}

func deleteCmd(svc *walletpkg.Service, id string) tea.Cmd {
	return func() tea.Msg {
		return deletedMsg{err: svc.Delete(id)}
	}
}

// Finish the quote before checking risk. Both results carry the same request ID.
func (m Model) quoteCmds(from, to swap.TokenInfo, usd, token string) tea.Cmd {
	id, f, addr, slip := m.swapRequest, m.flowSvc, m.current.Address, m.slippage
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		quote, amount := f.Quote, usd
		if token != "" {
			quote, amount = f.QuoteToken, token
		}
		q, err := quote(ctx, from, to, amount, slip, addr)
		return swapQuoteMsg{id: id, quote: q, err: err}
	}
}

func executeSwapCmd(f *swap.Flow, privateKey string, reviewed swap.ReviewedSwap, updates chan<- swap.Progress) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		return swapExecMsg{result: f.ExecuteWithProgress(ctx, privateKey, reviewed, func(v swap.Progress) {
			select {
			case updates <- v:
			default:
			}
		})}
	}
}

func btcQuoteCmd(p swap.BTCProvider, f *swap.Flow, req swapbtcpanel.QuoteRequestMsg, sender string, slippage float64) tea.Cmd {
	return func() tea.Msg {
		result := swapbtcpanel.QuoteResultMsg{ID: req.ID, Route: swapbtcpanel.RouteQuote{Provider: p.ID}}
		if f == nil {
			result.Route.Err = fmt.Errorf("swap service not configured")
			return result
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		result.Route = swapbtcpanel.RouteQuote(p.Quote(f, ctx, swap.BTCQuoteRequest{From: req.From, USD: req.USDAmount, Destination: req.BTCAddress, Sender: sender, Slippage: slippage}))
		result.Route.Provider = p.ID
		result.Route.QuoteOnly = p.Execute == nil
		return result
	}
}

func btcExecuteCmd(p swap.BTCProvider, f *swap.Flow, privateKey string, req swapbtcpanel.ExecuteRequestMsg) tea.Cmd {
	return func() tea.Msg {
		if f == nil {
			return swapbtcpanel.ExecutionResultMsg{ID: req.ID, Result: swap.FlowResult{Err: "swap service not configured"}}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		res := p.Execute(f, ctx, privateKey, req.Quote)
		return swapbtcpanel.ExecutionResultMsg{ID: req.ID, Result: res}
	}
}

// explorerAPIKeyEnv is the env var read at fetch time. Empty value disables
// explorer-API token discovery (chain-config tokens only).
const explorerAPIKeyEnv = "LAZYSWAP_EXPLORER_API_KEY"

func fetchBalancesCmd(svc *balance.Service, address, network string, request uint64) tea.Cmd {
	return func() tea.Msg {
		if svc == nil {
			return balancesFetchedMsg{request: request, chain: network, walletAddress: address, err: fmt.Errorf("balance service not configured")}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		bs, err := svc.FetchAll(ctx, address, os.Getenv(explorerAPIKeyEnv))
		return balancesFetchedMsg{request: request, chain: network, walletAddress: address, balances: bs, err: err}
	}
}

// switchChainCmd re-dials the balance + swap RPC services for chainKey off the
// UI thread. The previous services are closed by the handler once these are
// ready, so a failed dial leaves the current chain untouched.
func switchChainCmd(chainKey string) tea.Cmd {
	return func() tea.Msg {
		balSvc, err := balance.New(chainKey)
		if err != nil {
			return chainSwitchedMsg{chainKey: chainKey, err: err}
		}
		flowSvc, err := swap.NewFlow(chainKey)
		if err != nil {
			balSvc.Close()
			return chainSwitchedMsg{chainKey: chainKey, err: err}
		}
		return chainSwitchedMsg{chainKey: chainKey, balSvc: balSvc, flowSvc: flowSvc}
	}
}

func (m *Model) balancesCmdForCurrent() tea.Cmd { return m.loadBalances(false) }

func (m *Model) loadBalances(force bool) tea.Cmd {
	if m.current == nil {
		m.tokens.Reset()
		m.swapbtc.Reset()
		return nil
	}
	addr := m.current.Address
	subtitle := fmt.Sprintf("%s · %s", shortAddr(addr), m.chainName())
	m.tokens.SetSubtitle(subtitle)

	if cached, ok := m.balanceCache[addr]; ok && !force {
		m.showBalances(addr, cached)
		return nil
	}
	m.balanceRequest++
	m.tokens.SetLoading()
	return fetchBalancesCmd(m.balSvc, addr, m.chainKey, m.balanceRequest)
}
