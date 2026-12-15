package mainscreen

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/api"
	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
)

type alertForm struct {
	tokens                  []chain.TokenInfo
	index, direction, field int
	input                   textinput.Model
	err, network            string
}

var directions = []string{"both", "up", "down"}

func (m Model) newAlert(sel *balance.TokenBalance) Model {
	if !m.monitor.HasKey() {
		m.errMsg = "Press R in Alerts (2) to create a free account."
		return m
	}
	a := alertForm{network: m.chainKey, input: textinput.New()}
	a.input.SetValue("5")
	a.input.Width = 8
	a.input.CharLimit = 8
	for _, t := range chain.Get(m.chainKey).Tokens {
		a.tokens = append(a.tokens, t)
	}
	sort.Slice(a.tokens, func(i, j int) bool { return a.tokens[i].Symbol < a.tokens[j].Symbol })
	if sel != nil {
		a.index = len(a.tokens)
		for i, t := range a.tokens {
			if strings.EqualFold(t.Address, sel.Address) {
				a.index = i
			}
		}
		if a.index == len(a.tokens) {
			a.tokens = append(a.tokens, chain.TokenInfo{Address: sel.Address, Symbol: sel.Symbol})
		}
	}
	if len(a.tokens) == 0 {
		m.errMsg = "No supported tokens on this network."
		return m
	}
	m.errMsg = ""
	m.alert = a
	m.mode = modeAlertForm
	return m
}

func (a alertForm) body() string {
	rule := fmt.Sprintf("Notify me when %s moves %s (%s%%).", a.tokens[a.index].Symbol, []string{"in either direction", "up", "down"}[a.direction], a.input.Value())
	return menu(a.field, "Token       "+a.tokens[a.index].Symbol+" / "+a.network, "Direction   "+directions[a.direction], "Change (%)  "+a.input.View(), "Save alert") + "\n\n" + rule + "\nOnly sends notifications. No automatic selling.\n" + a.err + "\nUp/Down Move   Left/Right Change   Enter Next   Esc Cancel"
}

func (m Model) alertUpdate(msg tea.Msg) (Model, tea.Cmd) {
	a := &m.alert
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch k.String() {
	case "esc":
		m.mode = modeNormal
		return m, nil
	case "up":
		a.field = max(0, a.field-1)
	case "down", "tab":
		a.field = min(3, a.field+1)
	case "left", "right":
		delta := 1
		if k.String() == "left" {
			delta = -1
		}
		if a.field == 0 {
			a.index = (a.index + delta + len(a.tokens)) % len(a.tokens)
		}
		if a.field == 1 {
			a.direction = (a.direction + delta + 3) % 3
		}
	case "enter":
		if a.field == 3 {
			return m.saveAlert()
		}
		a.field++
	default:
		if a.field == 2 {
			a.input, _ = a.input.Update(k)
			a.err = ""
		}
	}
	if a.field == 2 {
		a.input.Focus()
	} else {
		a.input.Blur()
	}
	return m, nil
}

func (m Model) saveAlert() (Model, tea.Cmd) {
	a := m.alert
	pct, err := strconv.ParseFloat(strings.Replace(a.input.Value(), ",", ".", 1), 64)
	if err != nil || !(pct > 0 && pct <= 100) {
		m.alert.field = 2
		m.alert.input.Focus()
		m.alert.err = "Enter a percentage above 0 and up to 100."
		return m, nil
	}
	t := a.tokens[a.index]
	req := api.AddWatchRequest{TokenAddress: t.Address, TokenSymbol: t.Symbol, ThresholdPercent: pct, ChainKey: a.network, Direction: directions[a.direction]}
	m.mode = modeNormal
	m.notice = fmt.Sprintf("Saving %s alert...", t.Symbol)
	mon := m.monitor
	return m, func() tea.Msg {
		_, err := mon.AddWatch(context.Background(), req)
		return monitorAddedMsg{symbol: t.Symbol, err: err}
	}
}
