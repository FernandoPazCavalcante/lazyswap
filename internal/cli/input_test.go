package cli

import (
	"io"
	"os"
	"slices"
	"strings"
	"testing"
)

func call(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	prev := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	defer func() { os.Stderr = prev; _ = r.Close() }()
	out, code := captureStdout(t, func() int { return Run(args) })
	_ = w.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return out, string(b), code
}

func TestNoInputPreservesValues(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		disabled bool
	}{
		{"wallets export --keystore --no-input", "wallets export --keystore --no-input", false},
		{"--address --no-input --no-input", "--address --no-input", true},
		{"--chain -- --no-input", "--chain --", true},
		{"--chain bsc --wallet --no-input -- --no-input", "--chain bsc --wallet --no-input -- --no-input", false},
		{"--no-input --keystore", "--keystore", true},
		{"-- --no-input", "-- --no-input", false},
		{"--no-input --no-input", "", true},
	} {
		got, policy := arguments(strings.Fields(tc.in))
		if policy.disabled != tc.disabled || !slices.Equal(got, strings.Fields(tc.want)) {
			t.Errorf("%q: got %q, disabled=%t, want %q, disabled=%t", tc.in, got, policy.disabled, tc.want, tc.disabled)
		}
	}
	if (inputPolicy{disabled: true}).canAsk() {
		t.Fatal("input policy ignored")
	}
}

func TestInputContract(t *testing.T) {
	tempDAO(t)
	t.Setenv("LAZYSWAP_PASSWORD", "")
	for _, tc := range []struct {
		args string
		code int
	}{
		{"config show", 0}, {"wallets list --json", 0}, {"version", 0}, {"help ai", 0},
		{"swap 5 BNB USDT --quote-only", 1}, {"wallets export --keystore new.json", 1},
		{"config set-chain bogus", 1}, {"swpa", 2}, {"mcp --allow-trading", 1},
	} {
		words := strings.Fields(tc.args)
		out, diag, code := call(t, words...)
		if tc.code != code {
			t.Fatalf("%q got %d", tc.args, code)
		}
		for _, a := range [][]string{append([]string{"--no-input"}, words...), append(words, "--no-input")} {
			o, e, c := call(t, a...)
			if c != code || o != out || e != diag || strings.Contains(o+e, "\x1b") {
				t.Errorf("%q got %d %q %q", a, c, o, e)
			}
		}
	}
}

func TestNoInputRefusesPrompts(t *testing.T) {
	for _, a := range []string{"", "--plain", "--mouse", "swap --interactive", "set password"} {
		out, diag, code := call(t, strings.Fields("--no-input "+a)...)
		if code != 1 || out != "" || !strings.Contains(diag, "--no-input") {
			t.Errorf("prompt not blocked for %q", a)
		}
	}
}

func TestGoldenHelpAndErrors(t *testing.T) {
	tempDAO(t)
	t.Setenv("LAZYSWAP_PASSWORD", "")
	out, _, _ := call(t, "--help")
	checkGolden(t, "help", []byte(out))
	out, _, _ = call(t, "help", "ai")
	checkGolden(t, "connect-ai", []byte(out))
	var result strings.Builder
	for _, a := range []string{"swap", "swap abc BNB USDT", "swap 5 BNB USDT --quote-only", "config set-chain bogus", "--no-input --plain"} {
		_, diag, _ := call(t, strings.Fields(a)...)
		result.WriteString(diag)
	}
	checkGolden(t, "input-errors", []byte(result.String()))
}

func TestTerminalGuideAndSessionOutput(t *testing.T) {
	tempDAO(t)
	out, diag, code := call(t, "--no-input", "help", "terminal")
	if code != 0 || diag != "" {
		t.Fatal(code, diag)
	}
	checkGolden(t, "terminal", []byte(out))
	out, diag, code = call(t, "mcp", "--status", "--no-input", "--json")
	if code != 0 || diag != "" || out != "{\"sessions\":[],\"version\":1}\n" {
		t.Fatal(code, out, diag)
	}
	out, diag, code = call(t, "--no-input", "mcp", "--read-only", "--allow-trading", "--max-usd", "1")
	if code != 1 || out != "" || diag != "lazyswap: mcp: --read-only cannot be combined with --allow-trading\n" {
		t.Fatal(code, out, diag)
	}
}
