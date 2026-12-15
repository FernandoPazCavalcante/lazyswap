package swap

import (
	"context"
	"strings"
	"time"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
)

// ReviewedSwap binds the user's decision to a wallet, network and exact amounts.
type ReviewedSwap struct {
	WalletAddress, ChainKey string
	Quote                   FlowQuote
	QuotedAt                time.Time
}

func (r ReviewedSwap) matches(network, address string, fresh FlowQuote) bool {
	q := r.Quote
	return r.ChainKey == network && strings.EqualFold(r.WalletAddress, address) &&
		time.Since(r.QuotedAt) >= 0 && time.Since(r.QuotedAt) < time.Minute &&
		q.FromToken == fresh.FromToken && q.ToToken == fresh.ToToken &&
		q.FromTokenAmount == fresh.FromTokenAmount &&
		(!fresh.NeedsApproval || q.NeedsApproval) && coversMinimum(q, fresh)
}

func coversMinimum(q, fresh FlowQuote) bool {
	minOut, err := balance.ParseUnits(q.MinOutput, q.ToToken.Decimals)
	if err != nil || minOut.Sign() <= 0 {
		return false
	}
	next, err := balance.ParseUnits(fresh.EstimatedOutput, q.ToToken.Decimals)
	return err == nil && next.Cmp(minOut) >= 0
}

func (f *Flow) ExecuteReviewed(ctx context.Context, key string, r ReviewedSwap) FlowResult {
	return f.ExecuteWithProgress(ctx, key, r, nil)
}
func (f *Flow) ExecuteWithProgress(ctx context.Context, key string, r ReviewedSwap, report func(Progress)) FlowResult {
	q := r.Quote
	fail := func(msg string) FlowResult { return failResult(q.FromToken, q.ToToken, q.USDAmount, msg) }
	e, err := NewExecutor(f.client, key, f.chainKey)
	if err != nil {
		return fail("Cannot unlock the selected wallet.")
	}
	quote, amount, input := f.Quote, q.USDAmount, "$"+q.USDAmount
	if q.TokenInput {
		quote, amount, input = f.QuoteToken, q.FromTokenAmount, q.FromTokenAmount+" "+q.FromToken.Symbol
	}
	fresh, err := quote(ctx, q.FromToken, q.ToToken, amount, q.Slippage, r.WalletAddress)
	if err != nil {
		return fail("Cannot verify the price. No transaction sent.")
	}
	if !r.matches(f.chainKey, e.Address().Hex(), fresh) ||
		e.resolveDecimals(q.FromToken.Address) != q.FromToken.Decimals || e.resolveDecimals(q.ToToken.Address) != q.ToToken.Decimals {
		return fail("Quote expired or terms changed. No transaction sent. Review a new quote.")
	}
	e.reviewed = true
	e.report = report
	if report != nil {
		report(Progress{Stage: "Quote verified. Preparing transaction"})
	}
	res, err := e.executeFullSwap(ctx, q.FromToken.Address, q.ToToken.Address, q.FromTokenAmount, q.MinOutput, q.Slippage, q.NeedsApproval)
	if err != nil {
		return fail("Swap not confirmed. Check wallet activity before retrying.")
	}
	return FlowResult{Success: true, TxHash: res.TxHash, FromToken: q.FromToken.Symbol, ToToken: q.ToToken.Symbol, InputAmount: input, OutputAmount: res.OutputAmount, GasUsed: res.GasUsed}
}
