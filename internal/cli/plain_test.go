package cli

import (
	"fmt"
	"strings"
	"testing"

	"github.com/FernandoPazCavalcante/lazyswap/internal/settings"
	"github.com/FernandoPazCavalcante/lazyswap/internal/testrpc"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

func scriptedMenu(t *testing.T, answers, hidden []string) plainMenu {
	t.Helper()
	next := func(q *[]string, label string) string {
		if len(*q) == 0 {
			t.Fatalf("unexpected question %q", label)
		}
		answer := (*q)[0]
		*q = (*q)[1:]
		return answer
	}
	t.Cleanup(func() {
		if len(answers)+len(hidden) > 0 {
			t.Errorf("missed %d visible and %d hidden questions", len(answers), len(hidden))
		}
	})
	return plainMenu{
		checkLocal: func() bool {
			t.Fatal("unexpected MCP server check")
			return false
		},
		ask:    func(label string) string { return next(&answers, label) },
		hidden: func(_ int, label string) (string, error) { return next(&hidden, label), nil },
	}
}

func TestPlainServerCheckRequiresConsent(t *testing.T) {
	for _, answer := range []string{"", "n", "y"} {
		menu := scriptedMenu(t, []string{"6", answer, "0"}, nil)
		calls := 0
		menu.checkLocal = func() bool {
			calls++
			return true
		}
		out, code := captureStdout(t, menu.run)
		want := 0
		if answer == "y" {
			want = 1
		}
		shown := strings.Contains(out, "Local read-only server ready: true")
		if code != 0 || calls != want || shown != (want == 1) {
			t.Errorf("answer %q: code=%d, checks=%d, result shown=%t", answer, code, calls, shown)
		}
	}
}

func TestPlainNavigation(t *testing.T) {
	dao := tempDAO(t)
	menu := scriptedMenu(t, []string{
		"invalid", "1", "5", "1", "ethereum", "5", "2", "2", "5", "3", "",
		"5", "4", "5", "5", "n", "6", "n", "3", "", "", "0",
	}, nil)
	out, code := captureStdout(t, menu.run)
	if code != 0 || strings.Contains(out, "\x1b") {
		t.Fatal("menu failed or emitted terminal control codes")
	}
	for _, part := range []string{"Choose 0 through 9", "Choose 7", "codex mcp add", "--read-only"} {
		if !strings.Contains(out, part) {
			t.Errorf("missing %q", part)
		}
	}
	st, err := settings.Load(dao)
	if err != nil || st.ChainKey != "ethereum" || st.Slippage != 2 {
		t.Fatal("declined reset changed settings")
	}
	reset := scriptedMenu(t, []string{"5", "5", "y", "0"}, nil)
	captureStdout(t, reset.run)
	st, err = settings.Load(dao)
	if err != nil || st != settings.Defaults() {
		t.Fatal("confirmed reset did not restore defaults")
	}
}

func TestPlainWalletProtectsInputAndCancels(t *testing.T) {
	dao := tempDAO(t)
	const pw = "LocalPassword123"
	const phrase = "test test test test test test test test test test test junk"
	menu := scriptedMenu(t, []string{"7", "7", "8", "8", "7", "cancel", "7", "SHOW", "0"},
		[]string{"weak", pw, "mismatch", pw, pw, pw, phrase, "Wrong123", pw, pw, "wrong-word"})
	out, code := captureStdout(t, menu.run)
	if code != 0 || strings.Contains(out, pw) || strings.Contains(out, phrase) || !strings.Contains(out, "Wallet saved:") || strings.Count(out, "Cancelled. No wallet saved.") != 2 {
		t.Fatal("private import or cancellation failed")
	}
	rows, err := dao.FetchAll()
	if err != nil || len(rows) != 1 {
		t.Fatal("unexpected wallet count")
	}
	if _, err = wallet.Unlock(dao, pw); err != nil {
		t.Fatal(err)
	}
}

func TestPlainAlertRemovalRequiresConsent(t *testing.T) {
	dao := tempDAO(t)
	if err := dao.SetConfig("monitor_api_key", "fixture"); err != nil {
		t.Fatal(err)
	}
	fakeAlerts(t, "fixture", map[string]string{
		"GET /api/v1/watchlist":        `{"success":true,"data":[]}`,
		"POST /api/v1/watchlist":       `{"success":true,"data":{"id":"one"}}`,
		"DELETE /api/v1/watchlist/one": `{"success":true}`,
	})
	menu := scriptedMenu(t, []string{"4", "2", "4", "3", "USDT", "2.5", "down", "4", "6", "other", "n", "4", "6", "one", "y", "0"}, nil)
	out, _ := captureStdout(t, menu.run)
	if !strings.Contains(out, "No alerts.") || !strings.Contains(out, "Added one") || !strings.Contains(out, "Removed one") {
		t.Fatal("alert lifecycle incomplete")
	}
}

func TestPlainBalanceAndDefaultPreview(t *testing.T) {
	rpc := testrpc.New()
	t.Cleanup(rpc.Close)
	t.Setenv("LAZYSWAP_RPC_URL", rpc.URL)
	t.Setenv("LAZYSWAP_EXPLORER_API_KEY", "")
	addr := seedEncryptedWallet(t)
	menu := scriptedMenu(t, []string{"1", "2", "", "BNB", "BNB", "3", "2", "", "BNB", "USDT", "0,50", "", "0"}, nil)
	out, code := captureStdout(t, menu.run)
	if code != 0 || !strings.Contains(out, addr) || !strings.Contains(out, "min recv") || rpc.TxCount != 0 {
		t.Fatal("default preview should quote without submission")
	}
}

func TestPlainInputReadFailure(t *testing.T) {
	dao := tempDAO(t)
	m := scriptedMenu(t, []string{"7", "0"}, nil)
	m.hidden = func(int, string) (string, error) { return "", fmt.Errorf("read failed") }
	out, code := captureStdout(t, m.run)
	if ready, err := dao.IsEncryptionInitialised(); err != nil || ready || code != 0 || strings.Contains(out, "Wallet saved") {
		t.Fatal("failed input initialized the store or prevented exit")
	}
}
