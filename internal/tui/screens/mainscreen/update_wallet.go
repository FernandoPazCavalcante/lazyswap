package mainscreen

import (
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/importoverlay"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/seedoverlay"
	walletpkg "github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

// handleWalletMsg handles wallet CRUD results, balance fetches, and wallet
// selection changes. handled=false for any other message.
func (m Model) handleWalletMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case walletsRefreshedMsg:
		next, cmd := m.onWalletsRefreshed(msg)
		return next, cmd, true
	case createdMsg:
		next, cmd := m.onCreated(msg)
		return next, cmd, true
	case importedMsg:
		next, cmd := m.onImported(msg)
		return next, cmd, true
	case deletedMsg:
		next, cmd := m.onDeleted(msg)
		return next, cmd, true
	case balancesFetchedMsg:
		next, cmd := m.onBalancesFetched(msg)
		return next, cmd, true
	case seedoverlay.ConfirmedMsg:
		return m, saveConfirmedCmd(m.svc, msg.Phrase), true
	case seedoverlay.CloseMsg:
		m.seed = seedoverlay.Model{}
		m.mode = modeNormal
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) onWalletsRefreshed(msg walletsRefreshedMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.errMsg = "Could not load wallets. Check your local data folder."
		return m, nil
	}
	m.wallets = msg.wallets
	m.panel.SetWallets(msg.wallets)
	m.panel.MarkDefault(m.defaultWallet)
	if len(msg.wallets) == 0 && !m.setupDone && m.mode == modeNormal {
		m.mode = modeSetup
		m.choice = 0
	}
	m.setupDone = true
	if m.current != nil {
		m.panel.SelectByAddress(m.current.Address)
	} else if m.defaultWallet != "" {
		m.panel.SelectByAddress(m.defaultWallet)
	}
	if sel := m.panel.Selected(); sel != nil {
		m.setCurrentWallet(sel)
	} else if len(msg.wallets) > 0 {
		m.setCurrentWallet(&msg.wallets[0])
	} else {
		m.setCurrentWallet(nil)
	}
	refresh := m.balancesCmdForCurrent()
	return m, refresh
}

func (m Model) onCreated(msg createdMsg) (Model, tea.Cmd) {
	m.seed = seedoverlay.Model{}
	m.mode = modeNormal
	if msg.err != nil {
		m.errMsg = "Wallet creation failed. Keep your backup and check your data folder."
		return m, nil
	}
	m.notice = "Wallet created. Backup verified. Press Enter to see the address."
	m.errMsg = ""
	m.setCurrentWallet(msg.w)
	m.focus = focusLeft
	m.applyFocusStyles()
	return m, refreshWalletsCmd(m.svc)
}

func (m Model) onImported(msg importedMsg) (Model, tea.Cmd) {
	m.saving = false
	if msg.err != nil {
		m.imp.SetErr("Cannot import. Check word order, spelling and existing wallets.")
		return m, nil
	}
	m.mode = modeNormal
	m.imp = importoverlay.New()
	m.notice = "Wallet imported. Press Enter to see the address."
	m.errMsg = ""
	m.setCurrentWallet(msg.w)
	m.focus = focusLeft
	m.applyFocusStyles()
	return m, refreshWalletsCmd(m.svc)
}

func (m Model) onDeleted(msg deletedMsg) (Model, tea.Cmd) {
	m.mode = modeNormal
	m.saving = false
	if msg.err != nil {
		m.errMsg = "Could not remove this wallet. Check your local data folder."
		return m, nil
	}
	// Preserve an explicit default until the user chooses a replacement.
	// Clearing it would make wallet.Pick silently select the last wallet.
	m.notice = "Wallet removed from this device."
	if m.current != nil && strings.EqualFold(m.current.Address, m.defaultWallet) {
		m.notice = "Default wallet removed. Choose a new one with 3 then f."
	}
	m.setCurrentWallet(nil)
	return m, refreshWalletsCmd(m.svc)
}

func (m Model) onBalancesFetched(msg balancesFetchedMsg) (Model, tea.Cmd) {
	addr := msg.walletAddress
	if msg.chain != m.chainKey || msg.request != m.balanceRequest || m.current == nil || m.current.Address != addr {
		return m, nil
	}
	m.balanceErr[addr] = msg.err != nil
	if msg.err == nil {
		m.balanceCache[addr] = msg.balances
		m.balanceAt[addr] = time.Now()
	}
	m.showBalances(addr, m.balanceCache[addr])
	return m, nil
}

func (m *Model) showBalances(addr string, bs []balance.TokenBalance) {
	if len(bs) == 0 {
		m.tokens.SetError("Balance unavailable. Check your connection. Press r to retry.")
		m.swapbtc.SetBalances(nil)
		return
	}
	m.tokens.SetBalances(bs)
	m.swapbtc.SetBalances(bs)
	if m.balanceErr[addr] {
		m.tokens.SetSubtitle(shortAddr(addr) + " / " + m.chainName() + " / Stale " + m.balanceAt[addr].Format("15:04") + " - r retry")
	}
}

func (m *Model) setCurrentWallet(wallet *walletpkg.Wallet) {
	if (wallet == nil) != (m.current == nil) ||
		(wallet != nil && m.current != nil && wallet.Address != m.current.Address) {
		m.swapbtc.Reset()
	}
	m.current = wallet
}

// openBackupOverlay generates a phrase (not yet saved) and asks the user to
// prove they wrote it down before the wallet exists.
func (m Model) openBackupOverlay() (Model, tea.Cmd) {
	phrase, err := walletpkg.GenerateMnemonic()
	if err == nil {
		var picks [2]int
		if picks, err = seedoverlay.RandomPicks(len(strings.Fields(phrase))); err == nil {
			m.seed = seedoverlay.NewBackup(phrase, picks)
			m.seed.SetSize(m.width, m.height)
			m.mode = modeSeed
			return m, m.seed.Init()
		}
	}
	m.mode = modeNormal
	m.errMsg = "create: " + err.Error()
	return m, nil
}

// openRevealOverlay shows the selected wallet's phrase after re-checking the
// password against the store.
func (m Model) openRevealOverlay() (Model, tea.Cmd) {
	if m.current == nil || m.dao == nil {
		return m, nil
	}
	dao, addr := m.dao, m.current.Address
	m.seed = seedoverlay.NewReveal(addr, func(pw string) (string, error) {
		c, err := walletpkg.Unlock(dao, pw)
		if err != nil {
			return "", err
		}
		return walletpkg.NewService(dao, c).Reveal(addr)
	})
	m.seed.SetSize(m.width, m.height)
	m.mode = modeSeed
	return m, m.seed.Init()
}
