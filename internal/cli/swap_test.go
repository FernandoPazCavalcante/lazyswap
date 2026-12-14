package cli

import (
	"os"
	"testing"

	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
)

func TestTxURL(t *testing.T) {
	// "https://api.bscscan.com/api" → "https://bscscan.com/tx/<hash>"
	got := txURL(chain.Get("bsc"), "0xdeadbeef")
	want := "https://bscscan.com/tx/0xdeadbeef"
	if got != want {
		t.Fatalf("txURL = %q, want %q", got, want)
	}
}

func TestReadPasswordRefusesNonTerminalWithoutEnv(t *testing.T) {
	t.Setenv("LAZYSWAP_PASSWORD", "")
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = input
	defer func() { os.Stdin = old; _ = input.Close() }()
	if pw, err := readPassword(); err == nil || pw != "" {
		t.Fatal("expected noninteractive password refusal")
	}
}
