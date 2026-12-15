package swap

import (
	"testing"
	"time"
)

func TestReviewedTerms(t *testing.T) {
	q := FlowQuote{FromTokenAmount: "1", MinOutput: "9", EstimatedOutput: "10"}
	r := ReviewedSwap{"wallet", "chain", q, time.Now()}
	if !r.matches("chain", "wallet", q) || r.matches("other", "wallet", q) || r.matches("chain", "other", q) {
		t.Fatal("identity check")
	}
	for _, change := range []func(*FlowQuote){func(x *FlowQuote) { x.EstimatedOutput = "8" }, func(x *FlowQuote) { x.FromTokenAmount = "2" }, func(x *FlowQuote) { x.NeedsApproval = true }} {
		next := q
		change(&next)
		if r.matches("chain", "wallet", next) {
			t.Fatal("accepted changed terms")
		}
	}
	r.QuotedAt = time.Now().Add(-time.Minute)
	if r.matches("chain", "wallet", q) {
		t.Fatal("expired")
	}
}
