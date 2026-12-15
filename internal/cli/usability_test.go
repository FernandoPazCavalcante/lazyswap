package cli

import (
	"strings"
	"testing"
)

func TestGuidedHelp(t *testing.T) {
	out, code := captureStdout(t, func() int { return Run([]string{"help", "swap"}) })
	if code != 0 || !strings.Contains(out, "--quote-only") || strings.Contains(out, "mcp flags:") {
		t.Fatal("missing contextual help")
	}
}

func TestRejectNonfiniteAmount(t *testing.T) {
	for _, v := range []string{"NaN", "+Inf"} {
		if _, err := parseSwapArgs([]string{v, "BNB", "USDT"}); err == nil {
			t.Fatal(v)
		}
	}
}

func TestStrictReadOnlyAndJSON(t *testing.T) {
	dao := tempDAO(t)
	if err := dao.SetConfig("monitor_api_key", "not-public"); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"config", "show", "--json"}, {"wallets", "list", "--json"}} {
		out, code := captureStdout(t, func() int { return Run(args) })
		if code != 0 || strings.Contains(out, "not-public") || !strings.Contains(out, `"version":1`) {
			t.Fatal(out, code)
		}
	}
	if Run([]string{"mcp", "--read-only", "--allow-trading", "--max-usd", "1"}) != 1 {
		t.Fatal("conflicting options")
	}
	if Run([]string{"swap", "5", "BNB", "USDT", "--json", "--yes"}) != 1 {
		t.Fatal("json requires quote only")
	}
	if Run([]string{"config", "reset", "--yes"}) != 0 {
		t.Fatal("reset")
	}
	if key, _, _ := dao.GetConfig("monitor_api_key"); key != "not-public" {
		t.Fatal("lost alert account")
	}
}

func TestConfirmationMustBeSeparate(t *testing.T) {
	dao := tempDAO(t)
	if err := dao.SetConfig("setting_slippage", "2"); err != nil {
		t.Fatal(err)
	}
	if Run([]string{"config", "reset --yes"}) == 0 {
		t.Fatal("unexpected reset")
	}
	if v, _, _ := dao.GetConfig("setting_slippage"); v != "2" {
		t.Fatal("reset without confirmation")
	}
}

func TestNewHelpOutsideTTY(t *testing.T) {
	for _, name := range []string{"alerts add", "btc quote", "wallets create", "config reset", "completion"} {
		args := strings.Fields(name + " --help")
		out, code := captureStdout(t, func() int { return Run(args) })
		if code != 0 || !strings.Contains(out, "lazyswap ") {
			t.Fatal(name, code)
		}
	}
}
