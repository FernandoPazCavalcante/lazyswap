package mcp

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/FernandoPazCavalcante/lazyswap/internal/applog"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/settings"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
)

// flagDescs flattens risk flags into their descriptions for error text.
func flagDescs(fs []safety.Flag) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Desc
	}
	return out
}

// rpcTimeout bounds every handler that touches the chain, mirroring the CLI.
const rpcTimeout = 2 * time.Minute

// explorerAPIKeyEnv mirrors the TUI: set it to enable ERC-20 token discovery
// from explorer transfer history during get_balances.
const explorerAPIKeyEnv = "LAZYSWAP_EXPLORER_API_KEY"

// register adds every tool to srv. Trading tools (swap_execute, buy_pass) are
// registered only when Options.AllowTrading is set — absent tools cannot be
// called by a prompt-injected agent.
// readOnly / destructive build the annotation blocks. The hints are not
// decoration: MCP hosts use them to decide auto-permissions, so readOnlyHint
// is what lets a balance lookup run without a prompt, and destructiveHint is
// what makes the host ask a human before a swap.
func readOnly(title string) *sdk.ToolAnnotations {
	return &sdk.ToolAnnotations{Title: title, ReadOnlyHint: true}
}

func destructive(title string) *sdk.ToolAnnotations {
	yes := true
	return &sdk.ToolAnnotations{Title: title, DestructiveHint: &yes}
}

func (s *server) register(srv *sdk.Server) {
	sdk.AddTool(srv, &sdk.Tool{Name: "list_chains",
		Annotations: readOnly("List supported chains"),
		Description: "List supported chains with their swappable token symbols."}, s.listChains)
	sdk.AddTool(srv, &sdk.Tool{Name: "get_wallets",
		Annotations: readOnly("List wallet addresses"),
		Description: "List wallet addresses (never private keys)."}, s.getWallets)
	sdk.AddTool(srv, &sdk.Tool{Name: "get_balances",
		Annotations: readOnly("Fetch token balances"),
		Description: "Fetch token balances (with USD values) for a wallet on a chain."}, s.getBalances)
	sdk.AddTool(srv, &sdk.Tool{Name: "swap_quote",
		Annotations: readOnly("Quote a swap"),
		Description: "Quote a swap in USD terms: token amounts, estimated/min output. Read-only, does not trade."}, s.swapQuote)
	sdk.AddTool(srv, &sdk.Tool{Name: "get_settings",
		Annotations: readOnly("Read settings"),
		Description: "Read the persisted settings: chain, slippage, default wallet."}, s.getSettings)
	if s.opts.ReadOnly {
		return
	}
	sdk.AddTool(srv, &sdk.Tool{Name: "set_settings",
		Annotations: &sdk.ToolAnnotations{Title: "Update settings", IdempotentHint: true},
		Description: "Update persisted settings: default chain, slippage percent, default wallet."}, s.setSettings)

	if s.opts.AllowTrading {
		sdk.AddTool(srv, &sdk.Tool{Name: "swap_execute",
			Annotations: destructive("Execute an on-chain swap (moves funds)"),
			Description: fmt.Sprintf(
				"Execute an on-chain swap. Irreversible: it signs and broadcasts a transaction. "+
					"Capped at $%.2f per swap and $%.2f cumulatively for this server run. "+
					"Quote first with swap_quote.", s.opts.MaxUSD, s.budget())}, s.swapExecute)
	}
}

// ---- list_chains ----

type listChainsIn struct{}

type chainOut struct {
	Key          string   `json:"key"`
	Name         string   `json:"name"`
	ChainID      uint64   `json:"chainId"`
	NativeSymbol string   `json:"nativeSymbol"`
	Tokens       []string `json:"tokens" jsonschema:"swappable token symbols"`
	Default      bool     `json:"default" jsonschema:"true for the configured default chain"`
}

type listChainsOut struct {
	Chains []chainOut `json:"chains"`
}

func (s *server) listChains(ctx context.Context, req *sdk.CallToolRequest, in listChainsIn) (*sdk.CallToolResult, listChainsOut, error) {
	st, err := settings.Load(s.dao)
	if err != nil {
		return nil, listChainsOut{}, err
	}
	var out listChainsOut
	for _, key := range chain.OrderedKeys {
		c := chain.Get(key)
		out.Chains = append(out.Chains, chainOut{
			Key:          key,
			Name:         c.Name,
			ChainID:      c.ChainID,
			NativeSymbol: c.NativeSymbol,
			Tokens:       strings.Split(swap.AvailableSymbols(c), ", "),
			Default:      key == st.ChainKey,
		})
	}
	return nil, out, nil
}

// ---- get_wallets ----

type getWalletsIn struct{}

type walletOut struct {
	Address string `json:"address"`
	Default bool   `json:"default"`
}

type getWalletsOut struct {
	Wallets []walletOut `json:"wallets"`
}

func (s *server) getWallets(ctx context.Context, req *sdk.CallToolRequest, in getWalletsIn) (*sdk.CallToolResult, getWalletsOut, error) {
	ws, err := s.dao.FetchAll()
	if err != nil {
		return nil, getWalletsOut{}, err
	}
	st, err := settings.Load(s.dao)
	if err != nil {
		return nil, getWalletsOut{}, err
	}
	out := getWalletsOut{Wallets: []walletOut{}}
	for _, w := range ws {
		out.Wallets = append(out.Wallets, walletOut{
			Address: w.Address,
			Default: strings.EqualFold(w.Address, st.DefaultWallet),
		})
	}
	return nil, out, nil
}

// ---- get_balances ----

type getBalancesIn struct {
	Wallet string `json:"wallet,omitempty" jsonschema:"wallet address (default: configured default wallet)"`
	Chain  string `json:"chain,omitempty" jsonschema:"chain key (default: configured chain)"`
}

type balanceOut struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	Balance  string `json:"balance"`
	USDValue string `json:"usdValue,omitempty"`
}

type getBalancesOut struct {
	Chain    string       `json:"chain"`
	Wallet   string       `json:"wallet"`
	Balances []balanceOut `json:"balances"`
}

func (s *server) getBalances(ctx context.Context, req *sdk.CallToolRequest, in getBalancesIn) (*sdk.CallToolResult, getBalancesOut, error) {
	key, err := s.chainKey(in.Chain)
	if err != nil {
		return nil, getBalancesOut{}, err
	}
	w, err := s.pickWallet(in.Wallet)
	if err != nil {
		return nil, getBalancesOut{}, err
	}
	svc, err := s.balances(key)
	if err != nil {
		return nil, getBalancesOut{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()
	bs, err := svc.FetchAll(ctx, w.Address, os.Getenv(explorerAPIKeyEnv))
	if err != nil {
		return nil, getBalancesOut{}, err
	}
	out := getBalancesOut{Chain: key, Wallet: w.Address, Balances: []balanceOut{}}
	for _, b := range bs {
		out.Balances = append(out.Balances, balanceOut{
			Symbol:   b.Symbol,
			Name:     b.Name,
			Address:  b.Address,
			Balance:  b.Balance,
			USDValue: b.USDValue,
		})
	}
	return nil, out, nil
}

// ---- swap_quote / swap_execute ----

type swapIn struct {
	USD      float64 `json:"usd" jsonschema:"USD amount to swap, e.g. 5"`
	From     string  `json:"from" jsonschema:"source token symbol, e.g. BNB"`
	To       string  `json:"to" jsonschema:"destination token symbol, e.g. USDT"`
	Slippage float64 `json:"slippage,omitempty" jsonschema:"slippage percent; omit for the configured default"`
	Wallet   string  `json:"wallet,omitempty" jsonschema:"wallet address (default: configured default wallet)"`
	Chain    string  `json:"chain,omitempty" jsonschema:"chain key (default: configured chain)"`
}

// resolveSwap maps a swapIn to everything a quote or execute needs.
func (s *server) resolveSwap(in swapIn) (key string, from, to swap.TokenInfo, usd string, slip float64, err error) {
	if in.USD <= 0 {
		err = fmt.Errorf("usd must be a positive amount, got %v", in.USD)
		return
	}
	if key, err = s.chainKey(in.Chain); err != nil {
		return
	}
	c := chain.Get(key)
	if from, err = swap.ResolveToken(c, in.From); err != nil {
		return
	}
	if to, err = swap.ResolveToken(c, in.To); err != nil {
		return
	}
	if slip, err = s.slippage(in.Slippage); err != nil {
		return
	}
	usd = strconv.FormatFloat(in.USD, 'f', -1, 64)
	return
}

// swapQuoteOut is a FlowQuote plus the token risk verdict, so agents see the
// safety picture without an extra round-trip.
type swapQuoteOut struct {
	swap.FlowQuote
	Safety *safety.Report `json:"safety,omitempty" jsonschema:"risk report for the token being bought; absent for native/stablecoin buys"`
}

// riskReport assesses the destination token; nil when no check applies.
func (s *server) riskReport(ctx context.Context, key string, to swap.TokenInfo) *safety.Report {
	if !safety.ShouldCheck(chain.Get(key), to) {
		return nil
	}
	rep := s.safety.Check(ctx, key, to.Address)
	return &rep
}

func (s *server) swapQuote(ctx context.Context, req *sdk.CallToolRequest, in swapIn) (*sdk.CallToolResult, swapQuoteOut, error) {
	key, from, to, usd, slip, err := s.resolveSwap(in)
	if err != nil {
		return nil, swapQuoteOut{}, err
	}
	if err != nil {
		return nil, swapQuoteOut{}, err
	}
	w, err := s.pickWallet(in.Wallet)
	if err != nil {
		return nil, swapQuoteOut{}, err
	}
	f, err := s.flow(key)
	if err != nil {
		return nil, swapQuoteOut{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	q, err := f.Quote(ctx, from, to, usd, slip, w.Address)
	if err != nil {
		return nil, swapQuoteOut{}, err
	}
	return nil, swapQuoteOut{FlowQuote: q, Safety: s.riskReport(ctx, key, to)}, nil
}

func (s *server) swapExecute(ctx context.Context, req *sdk.CallToolRequest, in swapIn) (*sdk.CallToolResult, swap.FlowResult, error) {
	key, from, to, usd, slip, err := s.resolveSwap(in)
	if err != nil {
		return nil, swap.FlowResult{}, err
	}
	// Code-enforced guardrails: a prompt-injected agent cannot exceed the cap
	// or leave the allowlisted chains.
	if in.USD > s.opts.MaxUSD {
		applog.Infof("mcp swap_execute REFUSED (per-swap cap) usd=%v cap=%v", in.USD, s.opts.MaxUSD)
		return nil, swap.FlowResult{}, fmt.Errorf("refused: $%v exceeds the --max-usd per-swap cap of $%v", in.USD, s.opts.MaxUSD)
	}
	// Cumulative budget: the control that makes the cap a budget rather than a
	// rate limit. Booked before signing, so a loop cannot outrun it.
	remaining, ok := s.reserve(in.USD)
	if !ok {
		applog.Infof("mcp swap_execute REFUSED (budget exhausted) usd=%v remaining=%v", in.USD, remaining)
		return nil, swap.FlowResult{}, fmt.Errorf(
			"refused: $%v exceeds the remaining session budget of $%v (--max-usd-total $%v, already spent $%v)",
			in.USD, remaining, s.budget(), s.budget()-remaining)
	}
	applog.Infof("mcp swap_execute allowed usd=%v remaining budget=%v", in.USD, remaining)
	if !s.tradingChainAllowed(key) {
		return nil, swap.FlowResult{}, fmt.Errorf("refused: trading on %q is not in the --chain allowlist %v", key, s.opts.Chains)
	}
	// No human squints at a warning here, so a HIGH risk verdict is a refusal
	// unless the server was started with --allow-risky. Unknown (testnets, API
	// outage) stays advisory — refusing would brick testnet trading.
	if rep := s.riskReport(ctx, key, to); rep != nil && rep.Level == safety.LevelHigh && !s.opts.AllowRisky {
		return nil, swap.FlowResult{}, fmt.Errorf("refused: token risk is HIGH (%s) — restart with --allow-risky to override", strings.Join(flagDescs(rep.Flags), "; "))
	}
	if err != nil {
		return nil, swap.FlowResult{}, err
	}
	w, err := s.unlockWallet(in.Wallet)
	if err != nil {
		return nil, swap.FlowResult{}, err
	}
	f, err := s.flow(key)
	if err != nil {
		return nil, swap.FlowResult{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()

	res := f.Execute(ctx, w.PrivateKey, from, to, usd, slip)
	if !res.Success {
		applog.Infof("mcp swap_execute failed usd=%v err=%s", in.USD, res.Err)
		return nil, swap.FlowResult{}, fmt.Errorf("swap failed: %s", res.Err)
	}
	applog.Infof("mcp swap_execute ok usd=%v tx=%s remaining budget=%v", in.USD, res.TxHash, remaining)
	return nil, res, nil
}

// ---- get_settings / set_settings ----

type getSettingsIn struct{}

type settingsOut struct {
	Chain         string  `json:"chain"`
	Slippage      float64 `json:"slippage"`
	DefaultWallet string  `json:"defaultWallet,omitempty"`
}

func (s *server) getSettings(ctx context.Context, req *sdk.CallToolRequest, in getSettingsIn) (*sdk.CallToolResult, settingsOut, error) {
	st, err := settings.Load(s.dao)
	if err != nil {
		return nil, settingsOut{}, err
	}
	return nil, settingsOut{Chain: st.ChainKey, Slippage: st.Slippage, DefaultWallet: st.DefaultWallet}, nil
}

type setSettingsIn struct {
	Chain         string   `json:"chain,omitempty" jsonschema:"default chain key"`
	Slippage      *float64 `json:"slippage,omitempty" jsonschema:"default slippage percent (0-100)"`
	DefaultWallet string   `json:"defaultWallet,omitempty" jsonschema:"default wallet address"`
}

func (s *server) setSettings(ctx context.Context, req *sdk.CallToolRequest, in setSettingsIn) (*sdk.CallToolResult, settingsOut, error) {
	if in.Chain != "" {
		if !chain.Has(in.Chain) {
			return nil, settingsOut{}, fmt.Errorf("unknown chain %q (configured: %v)", in.Chain, chain.OrderedKeys)
		}
		if err := settings.SetChain(s.dao, in.Chain); err != nil {
			return nil, settingsOut{}, err
		}
	}
	if in.Slippage != nil {
		if err := settings.SetSlippage(s.dao, *in.Slippage); err != nil {
			return nil, settingsOut{}, err
		}
	}
	if in.DefaultWallet != "" {
		if _, err := s.pickWallet(in.DefaultWallet); err != nil {
			return nil, settingsOut{}, err
		}
		if err := settings.SetDefaultWallet(s.dao, in.DefaultWallet); err != nil {
			return nil, settingsOut{}, err
		}
	}
	return s.getSettings(ctx, req, getSettingsIn{})
}
