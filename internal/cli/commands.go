package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/FernandoPazCavalcante/lazyswap/internal/api"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/paths"
	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/settings"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

func (p inputPolicy) newCommands(args []string) (int, bool) {
	switch args[0] {
	case "completion":
		return completion(args[1:]), true
	case "alerts":
		return alerts(args[1:]), true
	case "btc":
		return bitcoin(args[1:]), true
	case "stop-loss":
		fmt.Fprintln(os.Stderr, "Stop loss is unavailable. Price alerts only notify you. See lazyswap help alerts.")
		return 2, true
	case "--plain":
		if len(args) == 1 {
			return plain(), true
		}
	}
	return p.extendedCommands(args)
}

func (p inputPolicy) extendedCommands(args []string) (int, bool) {
	// Match each argument separately, especially destructive confirmations.
	match := func(words ...string) bool { return slices.Equal(args, words) }
	switch {
	case len(args) >= 2 && args[0] == "wallets" && args[1] == "create":
		return p.createWallet(args[2:]), true
	case match("mcp", "--status"), match("mcp", "--status", "--json"):
		return sessionStatus(len(args) == 3), true
	case match("mcp", "--check"), match("mcp", "--check", "--json"):
		return localCheck(len(args) == 3), true
	case match("swap", "--interactive"):
		return guidedSwap(), true
	case match("config", "path"):
		fmt.Println(paths.DataDir())
		return 0, true
	case match("config", "reset"):
		return die("Reset keeps wallets and alerts. To confirm, run lazyswap config reset --yes"), true
	case match("config", "reset", "--yes"):
		return resetPreferences(), true
	case match("config", "show", "--json"), match("config", "--json"):
		return readJSON(false), true
	case match("wallets", "list", "--json"), match("wallets", "--json"):
		return readJSON(true), true
	}
	return 0, false
}

func emit(fields map[string]any) int {
	fields["version"] = 1
	if err := json.NewEncoder(os.Stdout).Encode(fields); err != nil {
		return die("write JSON: %v", err)
	}
	return 0
}

func readJSON(list bool) int {
	dao, err := wallet.Open()
	if err != nil {
		return die("Cannot open wallet data.")
	}
	defer func() { _ = dao.Close() }()
	st, err := settings.Load(dao)
	if err != nil {
		return die("Cannot read settings.")
	}
	data := map[string]any{"defaultWallet": nil}
	if st.DefaultWallet != "" {
		data["defaultWallet"] = st.DefaultWallet
	}
	if list {
		ws, err := dao.FetchAll()
		if err != nil {
			return die("Cannot read wallets.")
		}
		addresses := make([]string, 0, len(ws))
		for _, w := range ws {
			addresses = append(addresses, w.Address)
		}
		data["wallets"] = addresses
	} else {
		data["chain"] = st.ChainKey
		data["slippage"] = st.Slippage
	}
	return emit(data)
}

func resetPreferences() int {
	dao, err := wallet.Open()
	if err != nil {
		return die("Cannot open wallet data.")
	}
	defer func() { _ = dao.Close() }()
	if err := dao.ResetPreferences(); err != nil {
		return die("Could not reset preferences.")
	}
	fmt.Println("Preferences reset. Wallets and alerts kept.")
	return 0
}

func jsonQuote(ctx context.Context, a swapArgs, env swapEnv, address string, q swap.FlowQuote) int {
	fields := map[string]any{"chain": env.chainKey, "wallet": address, "quote": q, "safety": nil}
	if !a.noSafety && safety.ShouldCheck(env.c, env.toTok) {
		rep := safety.New().Check(ctx, env.chainKey, env.toTok.Address)
		if a.safetyBlock && rep.Level == safety.LevelHigh {
			return die("refusing to swap: token risk is HIGH")
		}
		fields["safety"] = rep
	}
	return emit(fields)
}

func alerts(args []string) int {
	if len(args) == 0 {
		return printTopic("alerts")
	}
	dao, err := wallet.Open()
	if err != nil {
		return die("Cannot open alert settings.")
	}
	defer func() { _ = dao.Close() }()
	key, _, err := dao.GetConfig("monitor_api_key")
	if err != nil {
		return die("Cannot read alert account.")
	}
	mon := api.NewMonitor("", key)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if args[0] == "register" && len(args) == 1 {
		if key != "" {
			return die("Already registered. Try lazyswap alerts status.")
		}
		acc, err := mon.Register(ctx)
		if err != nil {
			return die("%s", api.AlertError(err))
		}
		if acc.APIKey == "" || dao.SetConfig("monitor_api_key", acc.APIKey) != nil {
			return die("Could not save alert account.")
		}
		fmt.Println("Alert account created. Run lazyswap alerts link.")
		return 0
	}
	if !mon.HasKey() {
		return die("Run lazyswap alerts register to create a free alert account.")
	}
	if args[0] == "add" || args[0] == "remove" {
		return changeAlert(ctx, dao, mon, args)
	}
	return alertInfo(ctx, mon, args)
}

func alertInfo(ctx context.Context, mon *api.Monitor, args []string) int {
	asJSON := len(args) == 2 && args[1] == "--json"
	if slices.Equal(args, []string{"test", "--yes"}) {
		if err := mon.TestTelegram(ctx); err != nil {
			return die("%s", api.AlertError(err))
		}
		fmt.Println("Test accepted. Check your Telegram chat.")
		return 0
	}
	if len(args) > 1 && !asJSON {
		return die("See lazyswap help alerts.")
	}
	switch args[0] {
	case "link":
		link, err := mon.StartTelegramLink(ctx)
		if err != nil {
			return die("%s", api.AlertError(err))
		}
		if asJSON {
			return emit(map[string]any{"link": link})
		}
		fmt.Println("Open this private link and press Start:", link.DeepLink, "\nExpires", link.ExpiresAt, "\nRun lazyswap alerts status to check.")
		return 0
	case "status":
		linked, err := mon.TelegramLinked(ctx)
		if err != nil {
			return die("%s", api.AlertError(err))
		}
		if asJSON {
			return emit(map[string]any{"telegramLinked": linked})
		}
		fmt.Println("Telegram linked:", linked)
		return 0
	case "list":
		return listAlerts(ctx, mon, asJSON)
	}
	return die("See lazyswap help alerts.")
}

func listAlerts(ctx context.Context, mon *api.Monitor, asJSON bool) int {
	list, err := mon.Watchlist(ctx)
	if err != nil {
		return die("%s", api.AlertError(err))
	}
	if asJSON {
		return emit(map[string]any{"alerts": list})
	}
	if len(list) == 0 {
		fmt.Println("No alerts. Run lazyswap help alerts.")
	}
	for _, it := range list {
		fmt.Printf("%s  %s  %s  %g%%  %s\n", it.ID, it.TokenSymbol, it.Direction, it.ThresholdPct, it.ChainKey)
	}
	return 0
}

func changeAlert(ctx context.Context, dao *wallet.DAO, mon *api.Monitor, args []string) int {
	fs := flag.NewFlagSet("alerts", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	asJSON := fs.Bool("json", false, "structured output")
	if args[0] == "remove" {
		return removeAlert(ctx, mon, fs, args[1:], asJSON)
	}
	st, err := settings.Load(dao)
	if err != nil {
		return die("Cannot read settings.")
	}
	network := fs.String("chain", st.ChainKey, "network")
	symbol := fs.String("token", "", "symbol")
	pct := fs.Float64("change", 5, "percentage")
	dir := fs.String("direction", "both", "up, down or both")
	if fs.Parse(args[1:]) != nil || fs.NArg() != 0 || !chain.Has(*network) || !(*pct > 0 && *pct <= 100) || !slices.Contains([]string{"up", "down", "both"}, *dir) {
		return die("Check network, direction and percentage. See lazyswap help alerts.")
	}
	t, err := swap.ResolveToken(chain.Get(*network), *symbol)
	if err != nil || t.Address == swap.NativeSentinel {
		return die("Choose a supported non-native token.")
	}
	id, err := mon.AddWatch(ctx, api.AddWatchRequest{ChainKey: *network, TokenSymbol: t.Symbol, TokenAddress: t.Address, ThresholdPercent: *pct, Direction: *dir})
	if err != nil {
		return die("%s", api.AlertError(err))
	}
	if *asJSON {
		return emit(map[string]any{"id": id})
	}
	fmt.Println("Added", id, "- check delivery with lazyswap alerts status")
	return 0
}

func bitcoin(args []string) int {
	if len(args) < 3 || args[0] != "quote" {
		return die("usage: lazyswap btc quote <usd> <source token> [--address <BTC recipient>] [--json]")
	}
	dao, err := wallet.Open()
	if err != nil {
		return die("Cannot open wallet data.")
	}
	defer func() { _ = dao.Close() }()
	st, err := settings.Load(dao)
	if err != nil {
		return die("Cannot read settings.")
	}
	fs := flag.NewFlagSet("btc", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	addr := fs.String("address", "", "BTC destination")
	network := fs.String("chain", st.ChainKey, "network")
	sender := fs.String("wallet", "", "source wallet")
	asJSON := fs.Bool("json", false, "structured output")
	if fs.Parse(args[3:]) != nil || fs.NArg() != 0 || !chain.Has(*network) {
		return die("Check network and options. See lazyswap help bitcoin.")
	}
	from, err := swap.ResolveToken(chain.Get(*network), args[2])
	if err != nil {
		return die("%v", err)
	}
	ws, err := dao.FetchAll()
	if err != nil {
		return die("Cannot list wallets.")
	}
	w, err := wallet.Pick(ws, *sender, st.DefaultWallet)
	if err != nil {
		return die("%v", err)
	}
	f, err := swap.NewFlow(*network)
	if err != nil {
		return die("Network unavailable.")
	}
	defer f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req := swap.BTCQuoteRequest{From: from, USD: args[1], Destination: *addr, Sender: w.Address, Slippage: st.Slippage}
	return bitcoinEstimates(ctx, f, req, *asJSON)
}

func bitcoinEstimates(ctx context.Context, f *swap.Flow, req swap.BTCQuoteRequest, asJSON bool) int {
	var estimates []map[string]any
	if !asJSON {
		fmt.Println("Estimates only. Bitcoin cannot be sent.")
	}
	available := false
	for _, p := range swap.ActiveBTCProviders() {
		route := p.Quote(f, ctx, req)
		item := map[string]any{"provider": p.ID, "available": route.Err == nil}
		description := "Unavailable"
		switch route.Err {
		case nil:
			available = true
			item["quote"] = route.Quote
			description = route.Quote.EstimatedOutput + " BTC"
		case swap.ErrBTCDestinationRequired:
			description = "BTC address required"
		}
		if !asJSON {
			fmt.Println(p.ID, description)
		}
		estimates = append(estimates, item)
	}
	if asJSON && emit(map[string]any{"estimates": estimates, "quoteOnly": true}) != 0 {
		return 1
	}
	if !available {
		return die("No estimates available. Check the amount, destination and network.")
	}
	return 0
}

func removeAlert(ctx context.Context, mon *api.Monitor, fs *flag.FlagSet, args []string, asJSON *bool) int {
	id := fs.String("id", "", "alert ID")
	yes := fs.Bool("yes", false, "confirm removal")
	if fs.Parse(args) != nil || fs.NArg() != 0 || !*yes || *id == "" || strings.ContainsAny(*id, "/?.#%") {
		return die("Use alerts remove --id <id> --yes")
	}
	if err := mon.RemoveWatch(ctx, *id); err != nil {
		return die("%s", api.AlertError(err))
	}
	if *asJSON {
		return emit(map[string]any{"removed": *id})
	}
	fmt.Println("Removed", *id)
	return 0
}
