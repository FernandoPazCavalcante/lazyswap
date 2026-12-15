package swap

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/dex"
)

// Quote fetches a full USD-denominated swap quote for UI preview.
func (f *Flow) Quote(
	ctx context.Context,
	fromToken, toToken TokenInfo,
	usdAmount string,
	slippage float64,
	walletAddress string,
) (FlowQuote, error) {
	usd, err := strconv.ParseFloat(usdAmount, 64)
	if err != nil || usd <= 0 {
		return FlowQuote{}, errors.New("USD amount must be a positive number")
	}

	conv, err := f.ConvertUsdToTokenAmount(ctx, fromToken, usd)
	if err != nil {
		return FlowQuote{}, err
	}

	q, err := f.quoteUnits(ctx, fromToken, toToken, conv.TokenAmount, slippage, walletAddress)
	if err != nil {
		return FlowQuote{}, err
	}
	q.USDAmount = usdAmount
	q.USDAmountFormatted = FormatUSD(usd)
	q.FromTokenPriceLine = fmt.Sprintf("@ %s/%s", FormatUSD(conv.PricePerToken), fromToken.Symbol)
	return q, nil
}

// QuoteToken keeps the submitted source amount exact across preview and recheck.
func (f *Flow) QuoteToken(ctx context.Context, from, to TokenInfo, amount string, slippage float64, wallet string) (FlowQuote, error) {
	n, err := balance.ParseUnits(amount, from.Decimals)
	if err != nil || n.Sign() <= 0 || n.BitLen() > 256 {
		return FlowQuote{}, errors.New("invalid token amount")
	}
	q, err := f.quoteUnits(ctx, from, to, balance.FormatUnits(n, from.Decimals), slippage, wallet)
	q.TokenInput = true
	return q, err
}

func (f *Flow) quoteUnits(ctx context.Context, fromToken, toToken TokenInfo, fromTokenAmount string, slippage float64, walletAddress string) (FlowQuote, error) {

	fromAddr := f.ResolveAddress(fromToken.Address)
	toAddr := f.ResolveAddress(toToken.Address)

	provider := dex.NewUniswapV2(f.client, f.chainKey)
	quoteSvc := NewQuote(provider)
	dexQuote, err := quoteSvc.Get(ctx, fromAddr, toAddr, fromTokenAmount)
	if err != nil {
		return FlowQuote{}, err
	}

	minOutput, err := minOutputFor(dexQuote.EstimatedOutput, slippage, toToken.Decimals)
	if err != nil {
		return FlowQuote{}, err
	}

	needsApproval := false
	if fromToken.Address != NativeSentinel {
		needsApproval = f.checkNeedsApproval(ctx, fromAddr, walletAddress, fromToken.Decimals, fromTokenAmount)
	}

	return FlowQuote{
		FromToken:       fromToken,
		ToToken:         toToken,
		FromTokenAmount: fromTokenAmount,
		EstimatedOutput: dexQuote.EstimatedOutput,
		MinOutput:       minOutput,
		Slippage:        slippage,
		NeedsApproval:   needsApproval,
	}, nil
}
