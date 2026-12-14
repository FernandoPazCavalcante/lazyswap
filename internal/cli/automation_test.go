package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FernandoPazCavalcante/lazyswap/internal/paths"
	"github.com/FernandoPazCavalcante/lazyswap/internal/testrpc"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

func expectCLI(t *testing.T, code int, marker string, args ...string) string {
	t.Helper()
	out, err, got := call(t, args...)
	result := out
	if code != 0 {
		result = err
	}
	if got != code || !strings.Contains(result, marker) || (code == 0 && err != "") {
		t.Fatalf("args %q: exit %d, stdout %q, stderr %q, expected %d and %q", args, got, out, err, code, marker)
	}
	return out
}

func TestCreateWalletWithSeparateBackup(t *testing.T) {
	dao := tempDAO(t)
	file := filepath.Join(t.TempDir(), "wallet.json")
	t.Setenv("LAZYSWAP_PASSWORD", runTestPassword)
	t.Setenv(keystorePassphraseEnv, "BackupOnly43")
	args := []string{"--no-input", "wallets", "create", "--keystore", file, "--json"}
	out := expectCLI(t, 0, "keystore", args...)
	var result struct {
		Address, Keystore string
		Version           int
	}
	if json.Unmarshal([]byte(out), &result) != nil || result.Keystore != file || result.Version != 1 || result.Address == "" {
		t.Fatal("invalid creation response")
	}
	if strings.Contains(out, runTestPassword) || strings.Contains(out, "BackupOnly43") {
		t.Fatal("printed credentials")
	}
	if info, err := os.Stat(file); err != nil || info.Size() == 0 || info.Mode().Perm()&0077 != 0 {
		t.Fatal("missing or unprotected backup")
	}
	expectCLI(t, 1, "Existing files", args...)
	t.Setenv("LAZYSWAP_PASSWORD", "WrongPassword1")
	expectCLI(t, 1, "Cannot unlock", "wallets", "create", "--keystore", file+".other")
	key, err := wallet.Unlock(dao, runTestPassword)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := wallet.NewService(dao, key).FetchAll()
	if err != nil || len(rows) != 1 || rows[0].Address != result.Address {
		t.Fatal("creation retry modified wallet list")
	}
}

func TestCreateRejectsUnsafeInputBeforeInitialization(t *testing.T) {
	dao := tempDAO(t)
	file := filepath.Join(t.TempDir(), "new.json")
	expectCLI(t, 1, "--keystore", "wallets", "create")
	for _, tc := range []struct{ local, backup, message string }{
		{"", "", "no password"}, {"short", "", "at least 8"}, {"Onlyletters", "", "digit"},
		{runTestPassword, "", "no keystore passphrase"}, {runTestPassword, runTestPassword, "different backup"}, {runTestPassword, "tiny", "different backup"},
	} {
		t.Setenv("LAZYSWAP_PASSWORD", tc.local)
		t.Setenv(keystorePassphraseEnv, tc.backup)
		expectCLI(t, 1, tc.message, "--no-input", "wallets", "create", "--keystore", file)
	}
	if ready, err := dao.IsEncryptionInitialised(); err != nil || ready {
		t.Fatal("rejected input initialized the database")
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("unexpected backup")
	}
}

func TestDiscoveryAndValidation(t *testing.T) {
	tempDAO(t)
	for _, cmd := range []struct {
		args   string
		code   int
		marker string
	}{
		{"help setup", 0, "recovery words"}, {"help backup", 0, "--keystore"}, {"help bitcoin", 0, "btc quote"},
		{"help advanced", 0, "--plain"}, {"help wallets list", 0, "wallets list"}, {"help config set-chain", 0, "Networks"},
		{"help nonexistent", 1, "Unknown topic"}, {"completion bash", 0, "complete -W"}, {"completion fish", 0, "complete -c"},
		{"completion zsh", 0, "compdef"}, {"completion unknown", 1, "usage:"}, {"config path", 0, paths.DataDir()},
		{"config reset", 1, "--yes"}, {"stop-loss", 2, "only notify"}, {"--plain", 1, "terminal"}, {"swap --interactive", 1, "terminal"},
		{"mcp --status", 0, "No recent"}, {"mcp stray", 1, "Unexpected MCP"}, {"mcp --chain invalid", 1, "unknown chain"},
		{"btc", 1, "usage:"}, {"btc quote 10 BNB --chain invalid", 1, "Check network"}, {"btc quote 10 UNKNOWN", 1, "token"},
	} {
		expectCLI(t, cmd.code, cmd.marker, strings.Fields(cmd.args)...)
	}
	for _, typo := range []string{"swpa", "swa", "swaap", "swop"} {
		if !near(typo, "swap") {
			t.Errorf("no suggestion for %s", typo)
		}
	}
	if near("stop", "swap") || near("swap", "swapping") {
		t.Fatal("irrelevant suggestion")
	}
}

func TestQuoteOnlyJSONNeverBroadcasts(t *testing.T) {
	rpc := testrpc.New()
	t.Cleanup(rpc.Close)
	t.Setenv("LAZYSWAP_RPC_URL", rpc.URL)
	addr := seedEncryptedWallet(t)
	expectCLI(t, 0, addr, "config", "set-wallet", addr)
	expectCLI(t, 0, addr, "wallets", "list", "--json")
	out := expectCLI(t, 0, addr, "swap", "5", "BNB", "USDT", "--no-safety", "--quote-only", "--json", "--no-input")
	var result struct {
		Chain, Wallet string
		Quote         struct{ MinOutput string }
		Version       int
	}
	if json.Unmarshal([]byte(out), &result) != nil || result.Version != 1 || result.Chain != "bsc" || result.Wallet != addr || result.Quote.MinOutput == "" || rpc.TxCount != 0 {
		t.Fatal("invalid quote or unintended transaction")
	}
}
