package swapoverlay

import (
	"math/big"
	"strings"
	"time"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) expired() bool {
	return m.quote != nil && !m.quotedAt.IsZero() && time.Since(m.quotedAt) >= time.Minute
}

func (m *Model) setUnit(token bool) {
	m.tokenInput = token
	m.amount.SetValue("")
	m.quoteErr = ""
	m.amount.CharLimit = 16
	m.amount.Prompt = "$ "
	m.amount.Placeholder = "USD amount (e.g. 50)"
	if token {
		m.amount.CharLimit = 80
		m.amount.Prompt = m.selectedFrom.Symbol + " "
		m.amount.Placeholder = "Token amount"
	}
}

func (m Model) amountShortcut(k tea.KeyMsg) (Model, bool) {
	switch k.String() {
	case "u":
		m.setUnit(!m.tokenInput)
	case "x":
		for i, it := range m.from.Items() {
			if strings.EqualFold(it.(Item).Address, m.selectedTo.Address) {
				old := m.selectedFrom
				m.from.Select(i)
				m, _ = m.handleFromStep(tea.KeyMsg{Type: tea.KeyEnter})
				for j, d := range m.to.Items() {
					if strings.EqualFold(d.(Item).Address, old.Address) {
						m.to.Select(j)
						m.selectedTo = d.(Item)
						m.step = stepAmount
						break
					}
				}
				return m, true
			}
		}
		m.quoteErr = "Reverse requires a balance of the destination token."
	case "alt+1", "alt+2", "alt+3", "alt+4":
		parts := int64(k.Runes[0] - '0')
		t := m.selectedFrom
		if t.Raw == nil || t.Raw.Sign() <= 0 {
			m.quoteErr = "Refresh balances first."
			return m, true
		}
		if parts == 4 && t.Address == balance.NativeAddress {
			m.amount.SetValue("")
			m.quoteErr = "MAX unavailable. Leave native tokens for fees."
			return m, true
		}
		units := new(big.Int).Mul(t.Raw, big.NewInt(parts))
		units.Quo(units, big.NewInt(4))
		value := balance.FormatUnits(units, t.Decimals)
		if units.Sign() == 0 || len(value) > 80 {
			m.quoteErr = "Enter an amount manually."
			return m, true
		}
		m.setUnit(true)
		m.amount.SetValue(value)
		m.amount.CursorEnd()
	default:
		return m, false
	}
	return m, true
}
