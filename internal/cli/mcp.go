package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/FernandoPazCavalcante/lazyswap/internal/mcp"
)

// runMcp implements: lazyswap mcp [--allow-trading --max-usd <usd>] [--chain <keys>]
//
// Serves the MCP stdio server. Settings are writable unless --read-only is set; --allow-trading registers
// swap_execute and requires LAZYSWAP_PASSWORD plus a --max-usd cap.
// Errors go to stderr via die — stdout belongs to the JSON-RPC stream.
func runMcp(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	readOnly := fs.Bool("read-only", false, "disable settings changes and trading")
	allowTrading := fs.Bool("allow-trading", false, "register the swap_execute tool")
	maxUSD := fs.Float64("max-usd", 0, "per-swap USD cap (required with --allow-trading)")
	maxUSDTotal := fs.Float64("max-usd-total", 0, "cumulative USD budget for this server run (default: same as --max-usd)")
	chains := fs.String("chain", "", "comma-separated chain allowlist for trading tools")
	allowRisky := fs.Bool("allow-risky", false, "let swap_execute buy HIGH-risk tokens (default: refuse)")
	if err := fs.Parse(args); err != nil {
		return die("%v (try: lazyswap mcp --allow-trading --max-usd 20)", err)
	}

	if fs.NArg() != 0 {
		return die("Unexpected MCP argument. Run lazyswap help ai.")
	}
	var allow []string
	for _, k := range strings.Split(*chains, ",") {
		if k = strings.TrimSpace(k); k != "" {
			allow = append(allow, k)
		}
	}

	err := mcp.Run(context.Background(), mcp.Options{
		ReadOnly: *readOnly, AllowTrading: *allowTrading,
		MaxUSD:      *maxUSD,
		MaxUSDTotal: *maxUSDTotal,
		Chains:      allow,
		AllowRisky:  *allowRisky,
		Version:     version,
	})
	if err != nil {
		return die("mcp: %v", err)
	}
	return 0
}

func localCheck(asJSON bool) int {
	ok := mcp.CheckLocal()
	if asJSON {
		if emit(map[string]any{"localServerReady": ok, "readOnly": true}) != 0 {
			return 1
		}
	} else if ok {
		fmt.Println("Local read-only server OK. Check registration in your AI client.")
	}
	if !ok {
		return die("Local server check failed. Check your installation.")
	}
	return 0
}

func sessionStatus(asJSON bool) int {
	rows := mcp.Sessions()

	if asJSON {
		return emit(map[string]any{"sessions": rows})
	}
	if len(rows) == 0 {
		fmt.Println("No recent MCP sessions in this data folder.")
		return 0
	}
	for _, s := range rows {
		fmt.Printf("%s   %s", s.Updated.Local().Format("15:04:05"), s.Profile)
		if s.Profile == "Trader" {
			fmt.Printf("   $%.2f per trade   $%.2f of $%.2f remaining", s.Cap, max(0, s.Limit-s.Reserved), s.Limit)
		}
		fmt.Println()
	}
	return 0
}
