package swapoverlay

import (
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
)

func sampleBalances() []balance.TokenBalance {
	return []balance.TokenBalance{
		{Symbol: "BNB", Address: balance.NativeAddress, Decimals: 18, Balance: "0.5", BalanceRaw: big.NewInt(500000000000000000), USDValue: "$300.00"},
		{Symbol: "USDT", Address: "0x55d398326f99059fF775485246999027B3197955", Decimals: 18, Balance: "100", BalanceRaw: big.NewInt(100), USDValue: "$100.00"},
	}
}

func newOverlay(t *testing.T) Model {
	t.Helper()
	c := chain.Get("bsc")
	m := New(sampleBalances(), c)
	m.SetSize(120, 30)
	return m
}

func keyEnter() tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyEnter} }

func keyRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func keyEsc() tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyEsc} }

func TestEscFromStepFromEmitsCancel(t *testing.T) {
	m := newOverlay(t)
	_, cmd := m.Update(keyEsc())
	if cmd == nil {
		t.Fatalf("expected cancel cmd")
	}
	if _, ok := cmd().(CancelMsg); !ok {
		t.Fatalf("expected CancelMsg, got %T", cmd())
	}
}

func TestEnterAdvancesThroughSteps(t *testing.T) {
	m := newOverlay(t)
	if m.step != stepFrom {
		t.Fatalf("initial step %v", m.step)
	}

	m, _ = m.Update(keyEnter()) // pick first item in from list (BNB)
	if m.step != stepTo {
		t.Fatalf("after from-enter step %v, want stepTo", m.step)
	}
	if m.selectedFrom.Symbol != "BNB" {
		t.Fatalf("selectedFrom = %q", m.selectedFrom.Symbol)
	}

	// to-list defaults to first item; for BSC recommended starts with native.
	// Move down once so we don't pick the same token.
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m, _ = m.Update(keyEnter())
	if m.step != stepAmount {
		t.Fatalf("after to-enter step %v, want stepAmount", m.step)
	}
	if m.selectedTo.Symbol == "" || m.selectedTo.Symbol == m.selectedFrom.Symbol {
		t.Fatalf("selectedTo = %q (same as from %q)", m.selectedTo.Symbol, m.selectedFrom.Symbol)
	}
}

func TestAmountSubmitEmitsQuoteRequest(t *testing.T) {
	m := newOverlay(t)
	m, _ = m.Update(keyEnter()) // from
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m, _ = m.Update(keyEnter()) // to
	for _, r := range "50" {
		m, _ = m.Update(keyRune(r))
	}
	_, cmd := m.Update(keyEnter())
	if cmd == nil {
		t.Fatalf("expected quote-request cmd")
	}
	req, ok := cmd().(QuoteRequestMsg)
	if !ok {
		t.Fatalf("expected QuoteRequestMsg, got %T", cmd())
	}
	if req.USDAmount != "50" {
		t.Errorf("USDAmount = %q, want 50", req.USDAmount)
	}
}

func TestQuoteResultPopulatesPreviewAndExecuteFires(t *testing.T) {
	m := newOverlay(t)
	m, _ = m.Update(keyEnter())
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m, _ = m.Update(keyEnter())
	for _, r := range "50" {
		m, _ = m.Update(keyRune(r))
	}
	m, _ = m.Update(keyEnter()) // emits QuoteRequestMsg

	q := swap.FlowQuote{
		FromToken:          m.selectedFrom.toTokenInfo(),
		ToToken:            m.selectedTo.toTokenInfo(),
		USDAmount:          "50",
		USDAmountFormatted: "$50.00",
		FromTokenAmount:    "0.08",
		EstimatedOutput:    "12.0",
		MinOutput:          "11.94",
		Slippage:           0.5,
	}
	m, _ = m.Update(QuoteResultMsg{Quote: q})
	if m.step != stepPreview {
		t.Fatalf("after quote result step %v, want stepPreview", m.step)
	}
	if m.quote == nil || m.quote.MinOutput != "11.94" {
		t.Errorf("quote not stored: %+v", m.quote)
	}

	_, cmd := m.Update(keyRune('y'))
	if cmd == nil {
		t.Fatalf("expected execute-request cmd")
	}
	if _, ok := cmd().(ExecuteRequestMsg); !ok {
		t.Fatalf("expected ExecuteRequestMsg, got %T", cmd())
	}
}

func TestQuoteResultErrShownStaysInPreview(t *testing.T) {
	m := newOverlay(t)
	m, _ = m.Update(keyEnter())
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m, _ = m.Update(keyEnter())
	for _, r := range "50" {
		m, _ = m.Update(keyRune(r))
	}
	m, _ = m.Update(keyEnter())

	m, _ = m.Update(QuoteResultMsg{Err: errors.New("liquidity")})
	if m.step != stepPreview {
		t.Fatalf("step = %v, want stepPreview", m.step)
	}
	if m.quoteErr == "" {
		t.Errorf("quoteErr empty after err result")
	}
	// 'y' must NOT fire execute when there's an error.
	_, cmd := m.Update(keyRune('y'))
	if cmd != nil {
		t.Errorf("'y' on error preview should not fire execute, got %T", cmd())
	}
}

func TestSameTokenRefused(t *testing.T) {
	m := newOverlay(t)
	m, _ = m.Update(keyEnter()) // pick BNB as from
	for _, row := range m.to.Items() {
		if row.(Item).Address == m.selectedFrom.Address {
			t.Fatal("source included as destination")
		}
	}
	m, _ = m.Update(keyEnter())
	if m.step != stepAmount || m.selectedTo.Address == m.selectedFrom.Address {
		t.Fatal("invalid destination")
	}
}

func TestExecutionResultGoesToDone(t *testing.T) {
	m := newOverlay(t)
	m.step = stepExecuting
	m, _ = m.Update(ExecutionResultMsg{Result: swap.FlowResult{Success: true, TxHash: "0xabc"}})
	if m.step != stepDone {
		t.Fatalf("after execution result step %v, want stepDone", m.step)
	}
	// Any key dismisses.
	_, cmd := m.Update(keyRune('x'))
	if cmd == nil {
		t.Fatalf("expected cancel cmd on stepDone keypress")
	}
	if _, ok := cmd().(CancelMsg); !ok {
		t.Fatalf("expected CancelMsg, got %T", cmd())
	}
}

func TestNoExecutionWhileChecking(t *testing.T) {
	m := newOverlay(t)
	m.step = stepPreview
	m.quote = &swap.FlowQuote{}
	m.riskPending = true
	for _, k := range []tea.KeyMsg{keyEnter(), keyRune('y')} {
		if _, cmd := m.Update(k); cmd != nil {
			t.Fatal("submitted before risk result")
		}
	}
	m.step = stepExecuting
	if _, cmd := m.Update(keyEsc()); cmd != nil {
		t.Fatal("lost in-flight transaction")
	}
}

func TestInvalidInputStaysInForm(t *testing.T) {
	m := newOverlay(t)
	m.step = stepAmount
	for _, s := range []string{"abc", "NaN", "Inf", "0", "-1"} {
		m.amount.SetValue(s)
		if _, cmd := m.Update(keyEnter()); cmd != nil {
			t.Fatal("invalid quote", s)
		}
	}
}

func TestReviewNeedsExplicitDecision(t *testing.T) {
	m := newOverlay(t)
	m.step = stepPreview
	m.quote = &swap.FlowQuote{}
	m.risk = &safety.Report{Unknown: true}
	for _, key := range []rune{'y', 'v', 'R', 'y', 'v'} {
		var cmd tea.Cmd
		m, cmd = m.Update(keyRune(key))
		if cmd != nil || m.acknowledged {
			t.Fatal("skipped the risk acknowledgement")
		}
	}
	m, _ = m.Update(keyRune('R'))
	back, _ := m.Update(keyEnter())
	if back.step != stepAmount {
		t.Fatal("default must go back")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m, cmd := m.Update(keyEnter())
	if !m.Executing() || cmd == nil {
		t.Fatal("explicit confirm missing")
	}
}

func TestRetriesHaveDistinctIDs(t *testing.T) {
	m := newOverlay(t)
	m.step = stepAmount
	m.amount.SetValue("2")
	m, first := m.Update(keyEnter())
	m, _ = m.Update(QuoteResultMsg{Err: errors.New("offline")})
	m, next := m.Update(keyRune('r'))
	if first().(QuoteRequestMsg).ID == next().(QuoteRequestMsg).ID || m.RequestID() != 2 {
		t.Fatal("stale result could replace a new quote")
	}
}

func TestExpiredReviewCannotSubmit(t *testing.T) {
	m := newOverlay(t)
	m.step = stepPreview
	m.quotedAt = time.Now().Add(-time.Minute)
	m.quote = &swap.FlowQuote{}
	m.amount.SetValue("2")
	if _, cmd := m.Update(keyRune('y')); cmd != nil {
		t.Fatal("expired quote was submitted")
	}
	m, cmd := m.Update(keyRune('r'))
	if cmd == nil || m.quote != nil {
		t.Fatal("refresh must invalidate old terms")
	}
}
func TestPercentagePreservesBaseUnits(t *testing.T) {
	m := newOverlay(t)
	m, _ = m.Update(keyEnter())
	m, _ = m.Update(keyEnter())
	for _, k := range []rune{'1', '2', '3'} {
		m, _ = m.Update(keyRune(k))
	}
	if m.amount.Value() != "123" {
		t.Fatal("shortcut consumed numeric input")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Alt: true, Runes: []rune{'2'}})
	if m.amount.Value() != "0.25" {
		t.Fatal("expected half a native balance")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Alt: true, Runes: []rune{'4'}})
	if m.quoteErr == "" || m.amount.Value() == "0.5" {
		t.Fatal("cannot use native MAX without gas estimate")
	}
}

func TestSwapReversalAndExactQuote(t *testing.T) {
	m := newOverlay(t)
	m, _ = m.Update(keyEnter())
	for i, row := range m.to.Items() {
		if row.(Item).Symbol == "USDT" {
			m.to.Select(i)
			break
		}
	}
	m, _ = m.Update(keyEnter())
	m, _ = m.Update(keyRune('x'))
	if m.selectedFrom.Symbol != "USDT" || m.selectedTo.Symbol != "BNB" {
		t.Fatal("incorrect reverse pair")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Alt: true, Runes: []rune{'4'}})
	_, cmd := m.Update(keyEnter())
	if cmd == nil {
		t.Fatal("missing token quote")
	}
	q := cmd().(QuoteRequestMsg)
	if q.TokenAmount != "0.0000000000000001" || q.USDAmount != "" {
		t.Fatal("lost exact base units")
	}
}

func TestPreviewOnlyAndClippedTermsNeverSubmit(t *testing.T) {
	for _, preview := range []bool{true, false} {
		m := newOverlay(t)
		m.step = stepPreview
		q := swap.FlowQuote{FromTokenAmount: "2", MinOutput: "1"}
		if preview {
			m.PreviewOnly()
		} else {
			q.MinOutput = strings.Repeat("9", 80)
		}
		m, _ = m.Update(QuoteResultMsg{Quote: q})
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
		if _, cmd := m.Update(keyRune('y')); cmd != nil {
			t.Fatal("submitted an ineligible preview")
		}
	}
}
