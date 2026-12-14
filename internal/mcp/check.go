package mcp

import (
	"context"
	"os"
	"os/exec"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

var Assistants = []string{"Claude Code", "Codex", "Other MCP client"}

func ConnectCommand(index int) string {
	const cmd = "lazyswap mcp --read-only"
	switch index {
	case 0:
		return "claude mcp add --transport stdio lazyswap -- " + cmd
	case 1:
		return "codex mcp add lazyswap -- " + cmd
	default:
		return cmd
	}
}

// CheckLocal checks the installed binary over stdio, without registering it anywhere.
func CheckLocal() bool {
	path, err := os.Executable()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client := sdk.NewClient(&sdk.Implementation{Name: "lazyswap-check", Version: "1"}, nil)
	session, err := client.Connect(ctx, &sdk.CommandTransport{Command: exec.CommandContext(ctx, path, "mcp", "--read-only")}, nil)
	if err != nil {
		return false
	}
	defer func() { _ = session.Close() }()
	expected := map[string]bool{"get_wallets": true, "get_balances": true, "get_settings": true, "list_chains": true, "swap_quote": true}
	for t, e := range session.Tools(ctx, nil) {
		if e != nil || !expected[t.Name] {
			return false
		}
		delete(expected, t.Name)
	}
	return len(expected) == 0
}
