package swap

import (
	"context"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/ethereum/go-ethereum/core/types"
	"math/big"
	"testing"
)

func TestProgressRequiresSuccessfulReceipt(t *testing.T) {
	var p Progress
	e := Executor{chain: chain.Get("bsc"), report: func(v Progress) { p = v }}
	r := &types.Receipt{GasUsed: 21000, EffectiveGasPrice: big.NewInt(1000000000)}
	if e.checkReceipt(r, "Swap") == nil || p.Stage != "" {
		t.Fatal("reverted transaction reported as confirmed")
	}
	r.Status = types.ReceiptStatusSuccessful
	if err := e.checkReceipt(r, "Swap"); err != nil || p.Fee != "0.000021 BNB" {
		t.Fatalf("unexpected fee %s", p.Fee)
	}
}
func TestTokenQuoteRejectsInvalidUnitsBeforeRPC(t *testing.T) {
	f := Flow{}
	for _, v := range []string{"NaN", "-1", "0", "1.001"} {
		if _, err := f.QuoteToken(context.Background(), TokenInfo{Decimals: 2}, TokenInfo{}, v, 1, ""); err == nil {
			t.Fatal(v)
		}
	}
}
