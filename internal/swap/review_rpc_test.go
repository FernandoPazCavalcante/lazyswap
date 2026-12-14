package swap

import (
	"strings"
	"testing"
	"time"

	"github.com/FernandoPazCavalcante/lazyswap/internal/testrpc"
)

func reviewedFixture(t *testing.T) (*testrpc.Server, *Flow, ReviewedSwap) {
	t.Helper()
	rpc := testrpc.New()
	t.Cleanup(rpc.Close)
	f := fakeFlow(t, rpc)
	exec, err := NewExecutor(f.client, testPrivKey, f.chainKey)
	if err != nil {
		t.Fatal(err)
	}
	address := exec.Address().Hex()
	q, err := f.QuoteToken(t.Context(), bscToken(t, "BNB"), bscToken(t, "USDT"), "0.012345678901234567", 0.5, address)
	if err != nil {
		t.Fatal(err)
	}
	return rpc, f, ReviewedSwap{Quote: q, QuotedAt: time.Now(), ChainKey: f.chainKey, WalletAddress: address}
}

func TestReviewedExactTokenSwap(t *testing.T) {
	rpc, f, review := reviewedFixture(t)
	var events []Progress
	result := f.ExecuteWithProgress(t.Context(), testPrivKey, review, func(p Progress) { events = append(events, p) })
	if !result.Success || result.InputAmount != "0.012345678901234567 BNB" || rpc.TxCount != 1 {
		t.Fatalf("incorrect execution: %+v", result)
	}
	if len(events) != 3 || events[1].Hash == "" || events[2].Stage != "Swap confirmed" || events[2].Fee == "" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestReviewedSwapFailsClosed(t *testing.T) {
	rpc, f, review := reviewedFixture(t)
	invalid := review
	invalid.QuotedAt = time.Now().Add(-time.Minute)
	for _, item := range []struct {
		key    string
		review ReviewedSwap
		why    string
	}{
		{"bad-key", review, "unlock"}, {testPrivKey, invalid, "expired"},
	} {
		res := f.ExecuteReviewed(t.Context(), item.key, item.review)
		if res.Success || !strings.Contains(res.Err, item.why) || rpc.TxCount != 0 {
			t.Fatal("rejected terms must never reach broadcast")
		}
	}
	rpc.NoLiquidity = true
	if res := f.ExecuteReviewed(t.Context(), testPrivKey, review); res.Success || !strings.Contains(res.Err, "verify") || rpc.TxCount != 0 {
		t.Fatal("recheck did not stop the swap")
	}
}

func TestRevertedSwapNeverReportsConfirmation(t *testing.T) {
	rpc, f, review := reviewedFixture(t)
	rpc.RevertTx = true
	res := f.ExecuteWithProgress(t.Context(), testPrivKey, review, func(p Progress) {
		if p.Stage == "Swap confirmed" {
			t.Error("reverted receipt reported as confirmed")
		}
	})
	if res.Success || rpc.TxCount != 1 || !strings.Contains(res.Err, "not confirmed") {
		t.Fatal("bad revert handling")
	}
}
