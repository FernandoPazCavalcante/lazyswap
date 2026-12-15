package cli

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

// Only the command that requested --no-input loses access to prompts.
// In particular, it never implies consent to a transaction or reset.
type inputPolicy struct{ disabled bool }

func Interactive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stderr.Fd()))
}

func (p inputPolicy) canAsk() bool { return !p.disabled && Interactive() }

// Preserve literal flag values, including a file named "--no-input".
func arguments(args []string) ([]string, inputPolicy) {
	var p inputPolicy
	out := make([]string, 0, len(args))
	literal := false
	for i, arg := range args {
		if literal {
			out = append(out, arg)
			literal = false
			continue
		}
		if arg == "--" {
			out = append(out, args[i:]...)
			break
		}
		if arg == "--no-input" {
			p.disabled = true
			continue
		}
		out = append(out, arg)
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		switch strings.TrimLeft(arg, "-") {
		case "keystore", "address", "wallet", "chain", "slippage", "id", "change", "direction", "token", "max-usd", "max-usd-total", "version":
			literal = true
		}
	}
	return out, p
}

func (p inputPolicy) blocked(args []string) bool {
	if !p.disabled {
		return false
	}
	if len(args) == 0 {
		return true
	}
	switch args[0] {
	case "--plain", "--mouse", "set":
		return true
	case "swap":
		return len(args) == 2 && args[1] == "--interactive"
	}
	return false
}

// Non-interactive entry must not start Bubble Tea or write escape sequences.
func NoTerminal() int {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		// Match the original diagnostic when there is no controlling terminal.
		f, err := os.Open("/dev/tty")
		if err != nil {
			fmt.Fprintf(os.Stderr, "tui: could not open a new TTY: %v\n", err)
			return 1
		}
		_ = f.Close()
	}
	return die("Open an interactive terminal or run lazyswap help advanced.")
}
