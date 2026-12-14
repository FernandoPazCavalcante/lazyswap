package cli

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/screens/login"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

func (p inputPolicy) createWallet(args []string) int {
	fs := flag.NewFlagSet("wallets create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("keystore", "", "new encrypted backup file")
	asJSON := fs.Bool("json", false, "structured output")
	if fs.Parse(args) != nil || fs.NArg() != 0 || *path == "" {
		return die("Use lazyswap wallets create --keystore <new file> [--json]")
	}
	if _, err := os.Lstat(*path); !os.IsNotExist(err) {
		return die("Choose a new backup file. Existing files are protected.")
	}
	dao, err := wallet.Open()
	if err != nil {
		return die("Cannot open wallet data.")
	}
	defer func() { _ = dao.Close() }()
	ready, err := dao.IsEncryptionInitialised()
	if err != nil {
		return die("Cannot check wallet data.")
	}
	return p.saveNewWallet(dao, ready, *path, *asJSON)
}

func (p inputPolicy) saveNewWallet(dao *wallet.DAO, ready bool, path string, asJSON bool) int {
	local, err := p.readPassword()
	if err != nil {
		return die("%v", err)
	}
	if !ready {
		if hint := login.ValidatePassword(local); hint != "" {
			return die("%s", hint)
		}
		if os.Getenv("LAZYSWAP_PASSWORD") == "" {
			again, e := promptHidden(int(os.Stdin.Fd()), "Repeat new local password: ")
			if e != nil || again != local {
				return die("Local passwords do not match.")
			}
		}
	}
	pass, err := p.readKeystorePassphrase()
	if err != nil {
		return die("%v", err)
	}
	if pass == local || len(pass) < wallet.MinKeystorePassphrase {
		return die("Use a different backup password of at least %d characters.", wallet.MinKeystorePassphrase)
	}
	unlock := wallet.Unlock
	if !ready {
		unlock = wallet.Initialize
	}
	key, err := unlock(dao, local)
	if err != nil {
		return die("Cannot unlock wallet data. Check your local password and data folder.")
	}
	addr, err := wallet.NewService(dao, key).CreateWithBackup(pass, path)
	if err != nil {
		return die("Cannot create wallet: %v", err)
	}
	if asJSON {
		return emit(map[string]any{"address": addr, "keystore": path})
	}
	fmt.Println("Created", addr, "with encrypted backup at", path)
	return 0
}
