package mainscreen

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/FernandoPazCavalcante/lazyswap/internal/api"
	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
	tea "github.com/charmbracelet/bubbletea"
)

type market struct {
	id    uint64
	token balance.TokenBalance
	chart string
}

func (m Model) openMarket() (Model, tea.Cmd) {
	t := m.tokens.Selected()
	if t == nil {
		m.errMsg = "Select a token to inspect its price history."
		return m, nil
	}
	m.mode = modeMarket
	m.market = market{id: m.market.id + 1, token: *t}
	data, network, addr := m.market, m.chainKey, t.Address
	if addr == balance.NativeAddress {
		addr = chain.Get(network).WrappedNative
	}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		rows, err := api.PriceHistory(ctx, network, addr)
		data.chart = chart(rows)
		if err != nil {
			data.chart = "Price history unavailable. Check your connection and press r."
		}
		return data
	}
}
func chart(rows []api.PriceSample) string {
	sort.Slice(rows, func(i, j int) bool { return rows[i].At.Before(rows[j].At) })
	points := []float64{}
	for _, p := range rows {
		if p.USD > 0 && !p.At.IsZero() {
			points = append(points, p.USD)
		}
	}
	if len(points) < 2 {
		return "Not enough price data for this market."
	}
	low, high := points[0], points[0]
	for _, p := range points {
		low = min(low, p)
		high = max(high, p)
	}
	var graph strings.Builder
	n := min(40, len(points))
	for i := range n {
		v := points[i*(len(points)-1)/(n-1)]
		level := 0
		if high > low {
			level = int(7 * ((v - low) / (high - low)))
		}
		graph.WriteRune([]rune("▁▂▃▄▅▆▇█")[level])
	}
	last := points[len(points)-1]
	return fmt.Sprintf("Last sample  $%.6g   /   %+.2f%% over available samples\n%s\nLow $%.6g    High $%.6g", last, (last/points[0]-1)*100, graph.String(), low, high)
}
func (m Model) marketView() string {
	t := m.market.token
	label, price := "Market   /   24 hours", m.market.chart
	if t.Address == balance.NativeAddress {
		label += "   /   wrapped token prices"
	}
	if price == "" {
		price = theme.Loading("Fetching price history")
	}
	body := fmt.Sprintf("%s   /   %s\n%s\n\nPosition    %s %s   %s", t.Symbol, m.chainName(), t.Address, t.Balance, t.Symbol, t.USDValue)
	if m.current != nil && m.balanceErr[m.current.Address] {
		body += "  ! Stale"
	}
	return m.dialog(label, body+"\n\n"+price+"\n\n[r] Refresh prices   [a] Alert   [s] Swap   [Esc] Back")
}
func (m Model) marketKey(k tea.KeyMsg) (Model, tea.Cmd) {
	switch k.String() {
	case "r":
		return m.openMarket()
	case "a":
		m.mode = modeNormal
		return m.addSelectedTokenToAlerts()
	case "s":
		m.mode = modeNormal
		return m.openSwapOverlay()
	}
	return m, nil
}
