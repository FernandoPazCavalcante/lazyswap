package cli

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/mcp"
)

func interactive() bool {
	return Interactive()
}

type topic struct{ name, summary, example string }

var topics = []topic{
	{"terminal", "Keyboard shortcuts and session status", "Ctrl+P  Find an action    ?  Help    h  Session history\n1 Tokens   2 Alerts   3 Settings   4 Bitcoin quotes   5 AI Agents\nSelect a token and press Enter for market data or s to start a swap.\nAmount: u changes units, x reverses the pair, Alt+1 to Alt+4 use balance presets.\nAI Agents: t tests the local server, p shows prompts, v explains access, b shows sessions.\nlazyswap mcp --status [--json] lists recent local sessions without starting a server.\nUse --no-input with a command to disable questions. It never implies --yes."},
	{"setup", "Create or import a wallet", "Run lazyswap, choose a local password, then select Create or Import.\nWrite the recovery words on paper. Never share them. Test wallets only."},
	{"wallets", "List addresses", "lazyswap wallets list [--json]\nSee lazyswap help wallets create. Import or remove wallets in the app."},
	{"wallets create", "Create with an encrypted backup", "lazyswap wallets create --keystore ~/new-wallet.json [--json]\nUse a new file and a separate backup password. Keep both safe. Test wallets only."},
	{"wallets reveal", "Show your recovery words privately", "lazyswap wallets reveal [--address <address>]\nDo not share the words with anyone, including an AI."},
	{"wallets export", "Export an encrypted backup", "lazyswap wallets export --keystore ~/backup.json [--address <address>]\nChoose a new file. Use a separate password for the backup."},
	{"swap", "Preview or exchange tokens", "lazyswap swap --interactive\nlazyswap swap 5 BNB USDT --quote-only [--json]\nlazyswap swap 5 BNB USDT\nThe first number is USD. Use --quote-only to preview without sending.\nOptions: --chain <key> --wallet <address> --slippage <pct> --safety-block\nSee help advanced for unattended execution."},
	{"alerts", "Price notifications", "lazyswap alerts register\nlazyswap alerts add --token USDT --change 5 --direction down\nlazyswap alerts list [--json]\nlazyswap alerts link [--json]\nlazyswap alerts status [--json]\nlazyswap alerts test --yes\nlazyswap alerts remove --id <id> --yes\nUse up, down or both. Alerts never sell tokens. Stop loss is unavailable."},
	{"btc", "Compare Bitcoin estimates", "lazyswap btc quote 5 BNB [--address <BTC recipient>] [--json]\nQuotes only. Bitcoin cannot be sent in this version."},
	{"config", "Manage preferences", "lazyswap config show [--json]\nlazyswap config path\nlazyswap config set-wallet <address>\nlazyswap config set-chain <key>\nlazyswap config set-slippage 0.5\nlazyswap config reset --yes\nReset keeps wallets and alerts."},
	{"set", "Set a password for shell automation", "lazyswap set password\nUse only in a private shell. See help advanced."},
	{"mcp", "Connect an AI assistant", "In a separate terminal run the command for your client. Check registration in your AI client.\nlazyswap mcp --check [--json] tests only the local server.\nAsk the client to run get_settings and get_wallets. Never share recovery words.\n--read-only disables settings changes and trading. Default mcp allows settings changes."},
	{"update", "Check for updates", "lazyswap update --check\nlazyswap update [--version <tag>]"},
	{"version", "Show installed version", "lazyswap version"},
	{"completion", "Print shell completions", "lazyswap completion bash|zsh|fish"},
	{"help", "Show detailed instructions", "lazyswap help <topic>\nlazyswap help advanced"},
}

func startHelp() {
	fmt.Println("LazySwap  /  Test wallets only\n\n  lazyswap          Open your wallets\n  lazyswap --plain  Text menu for screen readers\n  lazyswap --mouse  Enable panel clicks and scrolling\n  --no-input        Disable all prompts. Never implies --yes.\n\nLearn by task")
	for _, t := range topics {
		fmt.Printf("  lazyswap help %-16s %s\n", t.name, t.summary)
	}
	fmt.Println("\n  lazyswap help advanced         CLI reference and automation options")
}

func topicFor(name string) (topic, bool) {
	switch name {
	case "backup":
		name = "wallets export"
	case "ai":
		name = "mcp"
	case "bitcoin":
		name = "btc"
	case "wallets list":
		name = "wallets"
	}
	for _, t := range topics {
		if name == t.name {
			return t, true
		}
	}
	for _, group := range []string{"config", "set", "alerts", "btc"} {
		if strings.HasPrefix(name, group+" ") {
			return topicFor(group)
		}
	}
	return topic{}, false
}

func (p inputPolicy) helpRequest(args []string) (int, bool) {
	if args[0] == "help" && len(args) > 1 && args[1] != "--help" {
		return printTopic(strings.Join(args[1:], " ")), true
	}
	if len(args) > 1 && slices.Contains([]string{"--help", "-h"}, args[len(args)-1]) && newHelpTopic(args[:len(args)-1]) {
		return printTopic(strings.Join(args[:len(args)-1], " ")), true
	}
	if !p.canAsk() {
		return 0, false
	}
	if len(args) == 1 {
		switch args[0] {
		case "help", "-h", "--help":
			startHelp()
			return 0, true
		case "swap":
			return die("For guided input run lazyswap swap --interactive. For examples run lazyswap help swap."), true
		}
	}
	if !slices.Contains([]string{"-h", "--help"}, args[len(args)-1]) {
		return 0, false
	}
	name := strings.Join(args[:len(args)-1], " ")
	if _, ok := topicFor(name); !ok {
		return 0, false
	}
	printTopic(name)
	switch name {
	case "update":
		return 2, true
	case "config show", "wallets list", "version", "help":
		return 0, true
	}
	return 1, true
}

func printTopic(name string) int {
	if name == "advanced" {
		usage(os.Stdout)
		fmt.Println("More: --plain, --mouse, mcp --read-only, swap --interactive, alerts, btc quote, completion. See lazyswap help <command>.")
		return 0
	}
	t, ok := topicFor(name)
	if !ok {
		return die("Unknown topic. Run lazyswap help.")
	}
	fmt.Printf("%s\n\n%s\n", t.summary, t.example)
	if t.name == "mcp" {
		fmt.Println(mcp.ConnectCommand(0))
		fmt.Println(mcp.ConnectCommand(1))
	}
	if t.name == "config" || t.name == "swap" {
		fmt.Println("Networks:", strings.Join(chain.OrderedKeys, ", "))
	}
	return 0
}

func commandNames() []string {
	var names []string
	for _, t := range topics {
		if !strings.Contains(t.name, " ") && t.name != "setup" && t.name != "terminal" {
			names = append(names, t.name)
		}
	}
	return names
}

func suggest(input string) int {
	fmt.Fprintf(os.Stderr, "Unknown command %q.\n", input)
	for _, name := range commandNames() {
		if near(input, name) {
			fmt.Fprintf(os.Stderr, "Did you mean %q? Try lazyswap help %s.\n", name, name)
			return 2
		}
	}
	fmt.Fprintln(os.Stderr, "Run lazyswap help to see available tasks.")
	return 2
}

func near(a, b string) bool {
	if len(a) < len(b) {
		return near(b, a)
	}
	if len(a)-len(b) > 1 {
		return false
	}
	for i := range len(a) {
		if i < len(b) && a[i] == b[i] {
			continue
		}
		if len(a) > len(b) {
			return a[i+1:] == b[i:]
		}
		return a[i+1:] == b[i+1:] || i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
	}
	return true
}

func completion(args []string) int {
	names := strings.Join(commandNames(), " ")
	if len(args) == 1 {
		switch args[0] {
		case "bash":
			fmt.Printf("complete -W '%s' lazyswap\n", names)
			return 0
		case "zsh":
			fmt.Printf("compdef '_arguments \"1:command:(%s)\"' lazyswap\n", names)
			return 0
		case "fish":
			fmt.Printf("complete -c lazyswap -f -n __fish_use_subcommand -a '%s'\n", names)
			return 0
		}
	}
	return die("usage: lazyswap completion bash|zsh|fish")
}

func newHelpTopic(args []string) bool {
	switch args[0] {
	case "alerts", "btc", "completion":
		return true
	}
	switch strings.Join(args, " ") {
	case "config path", "config reset", "wallets create":
		return true
	}
	return false
}
