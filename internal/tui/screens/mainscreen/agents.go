package mainscreen

import (
	"fmt"
	"strings"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/mcp"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
)

func (m Model) access() (string, string) {
	if len(m.sessions) == 0 {
		return "No session", "[5] Connect AI"
	}
	if len(m.sessions) == 1 {
		return m.sessions[0].Profile, "Local MCP"
	}
	for _, s := range m.sessions {
		if s.Profile == "Trader" {
			return "! Trader", fmt.Sprintf("%d local sessions", len(m.sessions))
		}
	}
	return fmt.Sprintf("%d sessions", len(m.sessions)), "[5] then [b]"
}
func (m Model) aiView() string {
	status := "[t] Test local server"
	switch {
	case m.testing:
		status = theme.Loading("Testing server")
	case m.ready:
		status = "✓ Local server ready"
	case m.tested:
		status = "! Local test failed"
	}
	heading := theme.Text().Foreground(theme.Violet).Bold(true).Render("◆ LazySwap MCP")
	next := "Run in a separate terminal"
	if m.aiChoice == 2 {
		next = "Server name: lazyswap   /   Transport: stdio   /   Command"
	}
	cmd := theme.Text().Render(mcp.ConnectCommand(m.aiChoice))
	body := spread(m.pageWidth()-4, heading, status) + "\n\n" + menu(m.aiChoice, mcp.Assistants...) + "\n\n" + next + "\n" + cmd
	if m.aiChoice == 2 {
		body += "\n" + `{"command":"lazyswap","args":["mcp","--read-only"]}`
	}
	body += "\n\nObserver setup   /   Read balances, addresses, quotes and settings.\nNo trading or settings changes.\n\nCheck registration in your client. Ask it to call get_settings\nand get_wallets. Never share passwords or recovery words."
	if m.width < 116 && m.aiChoice != 2 {
		body += "\n\n" + theme.Dim().Render(m.walletContext())
	}
	if m.height < 24 || m.width < 76 {
		body = menu(m.aiChoice, mcp.Assistants...) + "\n\nRead only. Run separately:\n" + cmd + "\nVerify get_settings in the client."
	}
	return theme.Box(m.pageWidth(), m.height-4, "AI Agents", body, true)
}
func (m Model) aiUpdate(msg tea.Msg) (Model, tea.Cmd) {
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	m.errMsg, m.notice = "", ""
	switch k.String() {
	case "up", "k", "left":
		m.aiChoice = max(0, m.aiChoice-1)
	case "down", "j", "right":
		m.aiChoice = min(2, m.aiChoice+1)
	case "t":
		if !m.testing {
			m.testing = true
			return m, func() tea.Msg { return serverChecked(mcp.CheckLocal()) }
		}
	case "c", "enter":
		m.copyText(mcp.ConnectCommand(m.aiChoice), "command for "+mcp.Assistants[m.aiChoice])
	case "p":
		m.mode = modePrompts
		m.cursor = 0
	case "v":
		m.mode = modeProfiles
	case "b":
		m.mode = modeSessions
		m.cursor = 0
	}
	return m, nil
}
func (m *Model) copyText(value, label string) {
	if clipboard.WriteAll(value) != nil {
		m.errMsg = "Copy unavailable. Select the text in your terminal."
	} else {
		m.notice = "Copied " + label
	}
}

var prompts = []string{
	"Show my portfolio across wallets. Include each chain and address. Mark unavailable balances as unknown.",
	"Get a quote for $100 of BNB to USDT on BSC. Do not place an order or change settings.",
	"Call get_settings and get_wallets. Check the default wallet and network. Report any mismatch without making changes.",
}

func (m Model) agentTool() string {
	switch m.mode {
	case modeProfiles:
		return m.dialog("MCP permissions   /   Reference only", "Action                  Observer   Assistant   Trader\n\nRead portfolio             yes        yes        yes\nRead settings              yes        yes        yes\nRequest quotes             yes        yes        yes\nChange settings             no        yes        yes\nExecute swaps               no         no        yes\n\nCopied setup uses Observer (--read-only).\nTrader requires separate authorization and spending limits.\n\n[Esc] Back")
	case modePrompts:
		return m.dialog("Prompt library", menu(m.cursor, "Portfolio overview", "Compare a quote", "Check trading context")+"\n\nPrompt preview\n"+prompts[m.cursor]+"\n\n[↑↓] Move    [Enter] Copy prompt    [Esc] Back")
	default:
		return m.dialog("Local MCP sessions   /   Last 10 seconds", m.budgetView()+"\n\n[↑↓] Switch session   [Esc] Back")
	}
}
func (m Model) budgetView() string {
	if len(m.sessions) == 0 {
		return "No recent session found in this data folder.\nOpen your AI client and ask it to call get_settings."
	}
	s := m.sessions[m.cursor]
	title := fmt.Sprintf("Session %d of %d   /   %s   /   Seen %s", m.cursor+1, len(m.sessions), s.Profile, s.Updated.Local().Format("15:04:05"))
	if s.Profile != "Trader" || s.Limit <= 0 {
		return title + "\n\nTrading disabled. No spending budget."
	}
	remaining := max(0, s.Limit-s.Reserved)
	n := int(min(1, remaining/s.Limit) * 24)
	return fmt.Sprintf("%s\n\n! Trading enabled\nPer trade   $%.2f\nSession     $%.2f\nReserved    $%.2f\nRemaining   $%.2f\n%s%s\n\nFailed requests may also consume budget.", title, s.Cap, s.Limit, s.Reserved, remaining, strings.Repeat("█", n), strings.Repeat("░", 24-n))
}
func (m Model) agentKey(k tea.KeyMsg) (Model, tea.Cmd) {
	last := len(prompts) - 1
	if m.mode == modeSessions {
		last = max(0, len(m.sessions)-1)
	}
	switch k.String() {
	case "up":
		m.cursor = max(0, m.cursor-1)
	case "down":
		m.cursor = min(last, m.cursor+1)
	case "c", "enter":
		if m.mode == modePrompts {
			m.copyText(prompts[m.cursor], "prompt")
			m.mode = modeNormal
		}
	}
	return m, nil
}
