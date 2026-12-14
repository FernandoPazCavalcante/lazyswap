// LazySwap TUI — Go rewrite entry point.
package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/applog"
	"github.com/FernandoPazCavalcante/lazyswap/internal/cli"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

func main() {
	// With arguments, run the non-interactive CLI; with none, launch the TUI.
	mouse := len(os.Args) == 2 && os.Args[1] == "--mouse"
	if len(os.Args) > 1 && !mouse {
		os.Exit(cli.Run(os.Args[1:]))
	}

	if !cli.Interactive() {
		os.Exit(cli.NoTerminal())
	}
	dao, err := wallet.Open()
	if err != nil {
		applog.Error("open dao", err)
		fmt.Fprintf(os.Stderr, "open dao: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = dao.Close() }()

	root, err := tui.NewRoot(dao, "")
	if err != nil {
		applog.Error("build root model", err)
		fmt.Fprintf(os.Stderr, "build root model: %v\n", err)
		os.Exit(1)
	}

	applog.Info("lazyswap starting")
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if mouse {
		opts = append(opts, tea.WithMouseCellMotion())
	}
	if _, err := tea.NewProgram(root, opts...).Run(); err != nil {
		applog.Error("tui exited with error", err)
		fmt.Fprintf(os.Stderr, "tui: %v\n", err)
		os.Exit(1)
	}
	applog.Info("lazyswap exited")
}
