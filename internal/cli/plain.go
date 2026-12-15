package cli

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/mcp"
	"github.com/FernandoPazCavalcante/lazyswap/internal/settings"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/seedoverlay"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/screens/login"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

// Keep the accessible mode linear, without terminal cursor controls.
func ask(label string) string {
	fmt.Print(label + " ")
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return strings.TrimSpace(line)
}

// Keep visible questions separate from masked input. Only the two entry
// points below construct a menu backed by the real terminal.
type plainMenu struct {
	checkLocal func() bool
	ask        func(string) string
	hidden     func(int, string) (string, error)
}

func plain() int {
	if !interactive() {
		return die("Open a terminal to use the guided menu. For scripts, run lazyswap help advanced.")
	}
	return (plainMenu{ask: ask, hidden: promptHidden, checkLocal: mcp.CheckLocal}).run()
}

func (m plainMenu) run() int {
	for {
		fmt.Println("\nLazySwap - beta. Test wallets only.\n1 Wallets and balances\n2 Preview or swap\n3 Export encrypted backup\n4 Price alerts\n5 Settings\n6 Connect AI\n7 Create wallet\n8 Import wallet\n9 Bitcoin quotes\n0 Exit")
		switch m.ask("Choose a number:") {
		case "", "0":
			return 0
		case "1":
			plainBalances()
		case "2":
			m.swap()
		case "3":
			m.export()
		case "4":
			m.alerts()
		case "5":
			m.settings()
		case "6":
			printTopic("ai")
			if m.ask("Test the local server? [y/N]") == "y" {
				fmt.Println("Local read-only server ready:", m.checkLocal())
			}
		case "7":
			m.wallet(false)
		case "8":
			m.wallet(true)
		case "9":
			bitcoin([]string{"quote", m.ask("USD amount:"), m.ask("Source token:"), "--address", m.ask("Optional BTC recipient:")})
		default:
			fmt.Println("Choose 0 through 9.")
		}
	}
}

func (m plainMenu) alerts() {
	fmt.Println("Notifications only. No automatic selling.")
	switch m.ask("1 Register  2 List  3 Add  4 Link Telegram  5 Status  6 Remove  7 Send test") {
	case "1":
		alerts([]string{"register"})
	case "2":
		alerts([]string{"list"})
	case "3":
		alerts([]string{"add", "--token", m.ask("Token:"), "--change", m.ask("Percentage:"), "--direction", m.ask("up, down or both:")})
	case "4":
		alerts([]string{"link"})
	case "5":
		alerts([]string{"status"})
	case "6":
		id := m.ask("Alert ID:")
		if id != "" && m.ask("Remove this alert? [y/N]") == "y" {
			alerts([]string{"remove", "--id", id, "--yes"})
		}
	case "7":
		alerts([]string{"test", "--yes"})
	}
}

func (m plainMenu) settings() {
	runConfig(nil)
	switch m.ask("1 Network  2 Price tolerance  3 Default wallet  4 Data location  5 Reset") {
	case "1":
		printTopic("config")
		runConfig([]string{"set-chain", m.ask("Network key:")})
	case "2":
		runConfig([]string{"set-slippage", m.ask("Percentage:")})
	case "3":
		listWallets()
		runConfig([]string{"set-wallet", m.ask("Wallet address:")})
	case "4":
		Run([]string{"config", "path"})
	case "5":
		if m.ask("Reset preferences and keep wallets and alerts? [y/N]") == "y" {
			resetPreferences()
		}
	}
}

func guidedSwap() int {
	if !interactive() {
		return die("Use a terminal or run lazyswap help swap for script options.")
	}
	return (plainMenu{ask: ask, hidden: promptHidden}).swap()
}

func (m plainMenu) swap() int {
	runConfig(nil)
	listWallets()
	addr := m.ask("Wallet address (blank for default):")
	from, to := m.ask("From token:"), m.ask("To token:")
	amount := strings.Replace(m.ask("USD amount:"), ",", ".", 1)
	if from == "" || to == "" || amount == "" || strings.EqualFold(from, to) || strings.HasPrefix(from, "-") || strings.HasPrefix(to, "-") || strings.HasPrefix(amount, "-") {
		return die("Enter two different tokens and a positive amount.")
	}
	args := []string{amount, from, to, "--wallet", addr, "--safety-block"}
	if m.ask("Preview only? [Y/n]") != "n" {
		args = append(args, "--quote-only")
	}
	return (inputPolicy{}).swapWithOptions(args, true)
}

func plainBalances() {
	dao, err := wallet.Open()
	if err != nil {
		die("Cannot open wallet data.")
		return
	}
	defer func() { _ = dao.Close() }()
	st, err := settings.Load(dao)
	if err != nil {
		die("Cannot load settings.")
		return
	}
	ws, err := dao.FetchAll()
	if err != nil {
		die("Cannot read wallets.")
		return
	}
	if len(ws) == 0 {
		fmt.Println("Choose 7 to create a wallet or 8 to import.")
		return
	}
	svc, err := balance.New(st.ChainKey)
	if err != nil {
		die("Cannot reach network.")
		return
	}
	defer svc.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for _, w := range ws {
		fmt.Println(st.ChainKey, w.Address)
		bs, err := svc.FetchAll(ctx, w.Address, os.Getenv("LAZYSWAP_EXPLORER_API_KEY"))
		if err != nil {
			fmt.Println("Balance unavailable. Check your connection.")
			continue
		}
		for _, b := range bs {
			fmt.Println(b.Symbol, b.Balance, b.USDValue)
		}
	}
}

func (m plainMenu) wallet(importing bool) {
	dao, err := wallet.Open()
	if err != nil {
		die("Cannot open wallet data.")
		return
	}
	defer func() { _ = dao.Close() }()
	ready, err := dao.IsEncryptionInitialised()
	if err != nil {
		die("Cannot check wallet data.")
		return
	}
	fd := int(os.Stdin.Fd())
	if !ready {
		pw, e := m.hidden(fd, "New local password (8+ characters, upper, lower and digit): ")
		if e != nil || login.ValidatePassword(pw) != "" {
			die("Check password requirements.")
			return
		}
		repeated, e := m.hidden(fd, "Repeat password: ")
		if e != nil || pw != repeated {
			die("Passwords do not match.")
			return
		}
		if _, err = wallet.Initialize(dao, pw); err != nil {
			die("Could not save password.")
			return
		}
	}
	pw, err := m.hidden(fd, "Unlock with your local password: ")
	if err != nil {
		return
	}
	svc, err := wallet.Unlock(dao, pw)
	if err != nil {
		die("Could not unlock. Check your password.")
		return
	}
	var phrase string
	if importing {
		phrase, err = m.hidden(fd, "Recovery words in order: ")
	} else {
		phrase = m.backup(fd)
	}
	if err != nil || phrase == "" {
		fmt.Println("Cancelled. No wallet saved.")
		return
	}
	w, err := wallet.NewService(dao, svc).Import(phrase)
	if err != nil {
		die("Check your recovery words and existing wallets.")
		return
	}
	fmt.Println("Wallet saved:", w.Address)
}

func (m plainMenu) backup(fd int) string {
	if m.ask("Recovery words will remain in terminal history. In a private session, type SHOW to continue.") != "SHOW" {
		return ""
	}
	phrase, err := wallet.GenerateMnemonic()
	if err != nil {
		return ""
	}
	words := strings.Fields(phrase)
	picks, err := seedoverlay.RandomPicks(len(words))
	if err != nil {
		return ""
	}
	fmt.Println("Write down these words offline. Never share them.")
	for i, w := range words {
		fmt.Println(i+1, w)
	}
	for _, i := range picks {
		word, e := m.hidden(fd, "Verify word "+strconv.Itoa(i+1)+": ")
		if e != nil || word != words[i] {
			return ""
		}
	}
	return phrase
}

func (m plainMenu) export() {
	listWallets()
	addr := m.ask("Wallet address (blank for default):")
	file := m.ask("New backup file path:")
	if file != "" {
		(inputPolicy{}).exportWallet([]string{"--keystore", file, "--address", addr})
	}
}
