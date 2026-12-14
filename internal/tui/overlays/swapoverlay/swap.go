// Package swapoverlay implements the modal swap flow.
//
// State machine: stepFrom → stepTo → stepAmount → stepPreview → stepExecuting
// → stepDone. ESC steps back; from stepFrom, ESC closes the overlay.
//
// Mirrors src/tui/panels/swap-panel.ts but greatly simplified: no THORchain,
// no custom-address entry (recommended + owned only). The parent screen owns
// the quoting / execution commands; this overlay only renders state and emits
// intent messages.
package swapoverlay

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
)

// ─── Public messages ─────────────────────────────────────────────────────────

// CancelMsg signals the parent to close the overlay.
type CancelMsg struct{}

// QuoteRequestMsg is emitted when the user finalises from/to/amount.
// The parent should run a Flow.Quote and send back QuoteResultMsg.
type QuoteRequestMsg struct {
	TokenAmount string
	ID          uint64
	From        swap.TokenInfo
	To          swap.TokenInfo
	USDAmount   string
}

// ExecuteRequestMsg is emitted when the user confirms the preview.
// The parent should run Flow.Execute and send back ExecutionResultMsg.
type ExecuteRequestMsg struct {
	Reviewed  swap.ReviewedSwap
	From      swap.TokenInfo
	To        swap.TokenInfo
	USDAmount string
}

// ─── Input messages (sent by parent) ─────────────────────────────────────────

// QuoteResultMsg carries the result of a QuoteRequestMsg. SafetyPending tells
// the overlay a SafetyResultMsg will follow (render "checking…" meanwhile).
type QuoteResultMsg struct {
	Quote         swap.FlowQuote
	Err           error
	SafetyPending bool
}

// SafetyResultMsg carries the async token risk report for the preview step.
type SafetyResultMsg struct {
	Report safety.Report
}

// ExecutionResultMsg carries the result of an ExecuteRequestMsg.
type ExecutionResultMsg struct {
	Result swap.FlowResult
}

// ─── State ───────────────────────────────────────────────────────────────────

type step int

const (
	stepFrom step = iota
	stepTo
	stepAmount
	stepPreview
	stepExecuting
	stepDone
)

// Model is the overlay state.
type Model struct {
	quoteOnly     bool
	from, to      list.Model
	amount        textinput.Model
	step          step
	width, height int

	choices                        []list.Item
	address, network, chainKey     string
	tokenInput                     bool
	started                        time.Time
	quotedAt                       time.Time
	requestID                      uint64
	confirm, acknowledged, details bool
	selectedFrom                   Item
	selectedTo                     Item
	usdAmount                      string

	quote                     *swap.FlowQuote
	quoteErr                  string
	execHash, fee, copyStatus string
	execMsg                   string // status banner during stepExecuting
	execRes                   *swap.FlowResult

	risk        *safety.Report
	riskPending bool
}

// New builds the overlay. balances should be the current wallet's tokens;
// c provides the recommended-token list + native metadata for the to-side.
func New(balances []balance.TokenBalance, c chain.Config) Model {
	fromItems := buildFromItems(balances)
	toItems := buildToItems(balances, c)

	ti := textinput.New()
	ti.Placeholder = "USD amount (e.g. 50)"
	ti.Prompt = "$ "
	ti.CharLimit = 16
	ti.Width = 24

	return Model{
		choices: toItems, from: newList("Swap from", fromItems),
		to:     newList("Swap to", toItems),
		amount: ti,
		step:   stepFrom,
	}
}

// Init kicks off the text-input cursor when the amount step is reached.
func (m Model) Init() tea.Cmd { return nil }

// SetSize lays out the inner widgets.
func (m *Model) SetSize(w, h int) {
	m.width, m.height = w, h
	listW := clampInt(w-8, 30, 72)
	listH := clampInt(h-12, 6, 18)
	m.from.SetSize(listW, listH)
	m.to.SetSize(listW, listH)
	m.amount.Width = clampInt(w-12, 12, 32)
}

// Update advances the state machine.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {

	case QuoteResultMsg:
		if m.step != stepPreview {
			return m, nil
		}
		if msg.Err != nil {
			m.quoteErr = msg.Err.Error()
			m.quote = nil
		} else {
			m.quotedAt = time.Now()
			m.quote = &msg.Quote
			m.quoteErr = ""
		}
		m.risk = nil
		m.riskPending = msg.Err == nil && msg.SafetyPending
		m.step = stepPreview
		return m, nil

	case SafetyResultMsg:
		r := msg.Report
		m.risk = &r
		m.riskPending = false
		return m, nil

	case swap.Progress:
		m.execMsg, m.execHash, m.fee = msg.Stage, msg.Hash, msg.Fee
		return m, nil
	case ExecutionResultMsg:
		r := msg.Result
		m.execRes = &r
		m.step = stepDone
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

// handleKey routes a keypress to the current step's handler.
func (m Model) handleKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	// Global ESC: step back, or cancel from the first step.
	if msg.Type == tea.KeyEsc {
		return m.stepBack()
	}

	switch m.step {
	case stepFrom:
		return m.handleFromStep(msg)
	case stepTo:
		return m.handleToStep(msg)
	case stepAmount:
		return m.handleAmountStep(msg)
	case stepPreview:
		return m.handlePreviewStep(msg)
	case stepExecuting:
		return m, nil
	case stepDone:
		if msg.String() == "c" && m.execHash != "" {
			m.copyStatus = "Transaction hash copied."
			if clipboard.WriteAll(m.execHash) != nil {
				m.copyStatus = "Clipboard unavailable. Select the hash above."
			}
			return m, nil
		}
		return m, func() tea.Msg { return CancelMsg{} }
	}
	return m, nil
}

func (m Model) handleFromStep(msg tea.KeyMsg) (Model, tea.Cmd) {
	if msg.Type == tea.KeyEnter {
		if it, ok := m.from.SelectedItem().(Item); ok {
			m.selectedFrom = it
			m.setUnit(false)
			var dest []list.Item
			for _, row := range m.choices {
				if !strings.EqualFold(row.(Item).Address, it.Address) {
					dest = append(dest, row)
				}
			}
			m.to.SetItems(dest)
			m.to.Select(0)
			m.step = stepTo
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.from, cmd = m.from.Update(msg)
	return m, cmd
}

func (m Model) handleToStep(msg tea.KeyMsg) (Model, tea.Cmd) {
	if msg.Type == tea.KeyEnter {
		if it, ok := m.to.SelectedItem().(Item); ok {
			if strings.EqualFold(it.Address, m.selectedFrom.Address) {
				// Refuse same-token swap; keep cursor on the to list.
				return m, nil
			}
			m.selectedTo = it
			m.step = stepAmount
			m.amount.Focus()
			return m, textinput.Blink
		}
	}
	var cmd tea.Cmd
	m.to, cmd = m.to.Update(msg)
	return m, cmd
}

func (m Model) handleAmountStep(msg tea.KeyMsg) (Model, tea.Cmd) {
	if next, ok := m.amountShortcut(msg); ok {
		return next, nil
	}
	if msg.Type == tea.KeyEnter {
		v := strings.Replace(strings.TrimSpace(m.amount.Value()), ",", ".", 1)
		token, usd := "", v
		if m.tokenInput {
			token, usd = v, ""
			raw, err := balance.ParseUnits(v, m.selectedFrom.Decimals)
			if err != nil || raw.Sign() <= 0 || m.selectedFrom.Raw == nil || raw.Cmp(m.selectedFrom.Raw) > 0 {
				m.quoteErr = "Enter a positive token amount within your balance."
				return m, nil
			}
			if m.selectedFrom.Address == balance.NativeAddress && raw.Cmp(m.selectedFrom.Raw) == 0 {
				m.quoteErr = "Leave some native tokens for network fees."
				return m, nil
			}
		} else if amount, err := strconv.ParseFloat(v, 64); err != nil || !(amount > 0 && amount <= math.MaxFloat64) {
			m.quoteErr = "Enter a positive USD amount, e.g. 5.00."
			return m, nil
		}
		m.requestID++
		m.usdAmount = usd
		m.step = stepPreview
		m.quoteErr = ""
		m.quote = nil
		m.risk = nil
		m.riskPending = false
		m.details = false
		m.acknowledged = false
		m.confirm = false
		m.amount.Blur()
		return m, func() tea.Msg {
			return QuoteRequestMsg{
				ID:        m.requestID,
				From:      m.selectedFrom.toTokenInfo(),
				To:        m.selectedTo.toTokenInfo(),
				USDAmount: usd, TokenAmount: token,
			}
		}
	}
	var cmd tea.Cmd
	m.quoteErr = ""
	m.amount, cmd = m.amount.Update(msg)
	return m, cmd
}

func (m Model) RequestID() uint64 { return m.requestID }

func (m *Model) StartAfter(id uint64) { m.requestID = id }

func (m *Model) SetContext(address, network, chainKey string) {
	m.address, m.network, m.chainKey = address, network, chainKey
}

func (m Model) Executing() bool { return m.step == stepExecuting }

func (m Model) Previewing() bool { return m.step == stepPreview }

func (m Model) Dirty() bool { return m.step != stepDone && m.amount.Value() != "" }

func (m Model) needsWarning() bool {
	return m.risk != nil && (m.risk.Unknown || m.risk.Level == safety.LevelHigh) && !m.acknowledged
}

func (m Model) handlePreviewStep(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if key == "n" {
		return m.stepBack()
	}
	if key == "r" && (m.quoteErr != "" || m.expired()) {
		m.step = stepAmount
		return m.handleAmountStep(tea.KeyMsg{Type: tea.KeyEnter})
	}
	if m.quote == nil || m.riskPending || m.quoteErr != "" || m.expired() {
		return m, nil
	}
	return m.reviewKey(key)
}

func (m Model) reviewKey(key string) (Model, tea.Cmd) {
	if key == "v" && m.risk != nil {
		m.details = !m.details
		m.confirm = false
		return m, nil
	}
	if m.details {
		return m, nil
	}
	if m.quoteOnly || !m.termsFit() {
		if key == "enter" {
			return m.stepBack()
		}
		return m, nil
	}
	if m.needsWarning() {
		if key == "R" {
			m.acknowledged = true
		}
		return m, nil
	}
	switch key {
	case "up", "k", "left":
		m.confirm = false
	case "down", "j", "right":
		m.confirm = true
	case "enter", "y":
		if key == "enter" && !m.confirm {
			return m.stepBack()
		}
		m.step = stepExecuting
		m.started = time.Now()
		m.execMsg = "Checking the reviewed terms before sending..."
		reviewed := swap.ReviewedSwap{WalletAddress: m.address, ChainKey: m.chainKey, Quote: *m.quote, QuotedAt: m.quotedAt}
		return m, func() tea.Msg {
			return ExecuteRequestMsg{From: reviewed.Quote.FromToken, To: reviewed.Quote.ToToken, USDAmount: m.usdAmount, Reviewed: reviewed}
		}
	}
	return m, nil
}

// stepBack rewinds one step, or emits CancelMsg if we're already at stepFrom.
func (m Model) stepBack() (Model, tea.Cmd) {
	switch m.step {
	case stepFrom:
		return m, func() tea.Msg { return CancelMsg{} }
	case stepTo:
		m.step = stepFrom
	case stepAmount:
		m.amount.Blur()
		m.step = stepTo
	case stepPreview:
		m.step = stepAmount
		m.amount.Focus()
		m.quote = nil
		m.quoteErr = ""
		return m, textinput.Blink
	case stepDone:
		return m, func() tea.Msg { return CancelMsg{} }
	}
	return m, nil
}

func (m *Model) PreviewOnly() { m.quoteOnly = true }
func (m *Model) SelectSource(address string) {
	for i, it := range m.from.Items() {
		if strings.EqualFold(it.(Item).Address, address) {
			m.from.Select(i)
			return
		}
	}
}
