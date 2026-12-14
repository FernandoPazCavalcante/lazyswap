package mainscreen

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/settings"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

func press(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestSelectionDoesNotMutatePreferences(t *testing.T) {
	m := modelWithWallet(t)
	m, _ = m.Update(walletsRefreshedMsg{wallets: []wallet.Wallet{*m.current}})
	st, err := settings.Load(m.dao)
	if err != nil || st.DefaultWallet != "" {
		t.Fatal("selection persisted")
	}
	m, _ = m.Update(press("2"))
	m, _ = m.Update(press("d"))
	if m.mode != modeNormal {
		t.Fatal("wallet deletion outside wallets")
	}
}

func TestRefreshBypassesCache(t *testing.T) {
	m := modelWithWallet(t)
	m.balanceCache[m.current.Address] = []balance.TokenBalance{{Symbol: "sample"}}
	_, cmd := m.Update(press("r"))
	if cmd == nil {
		t.Fatal("refresh didn't issue request")
	}
}

func TestAlertShortcutUsesRealTab(t *testing.T) {
	m, _ := newModel(t).Update(press("a"))
	if !strings.Contains(m.errMsg, "2") {
		t.Fatal(m.errMsg)
	}
}

func TestEmptyStoreGuidesSetup(t *testing.T) {
	m, _ := newModel(t).Update(walletsRefreshedMsg{})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeConfirmCreate {
		t.Fatal("missing privacy warning before showing recovery words")
	}
	m, _ = m.Update(press("y"))
	if m.mode != modeSeed {
		t.Fatal("y should start backup")
	}
}

func TestWalletChangesBeforeNextKey(t *testing.T) {
	m := newModel(t)
	m, _ = m.Update(walletsRefreshedMsg{wallets: []wallet.Wallet{{ID: "1", Address: "a"}, {ID: "2", Address: "b"}}})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.current.Address != "b" {
		t.Fatal("action could use the previous wallet")
	}
	m, _ = m.Update(press("3"))
	m, _ = m.Update(press("f"))
	st, err := settings.Load(m.dao)
	if err != nil || st.DefaultWallet != "b" {
		t.Fatal("default was not saved explicitly", st, err)
	}
}

func TestConnectFromSetup(t *testing.T) {
	m, _ := newModel(t).Update(walletsRefreshedMsg{})
	for range 2 {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.activeTab != tabAI || m.mode != modeNormal || m.focus != focusRight {
		t.Fatal("AI setup")
	}
	m, _ = m.Update(press("t"))
	m, _ = m.Update(serverChecked(true))
	if !strings.Contains(m.notice, "Local server OK") {
		t.Fatal(m.notice)
	}
}

func TestSmallWindowDoesNotAcceptHiddenActions(t *testing.T) {
	m := modelWithWallet(t)
	m.SetSize(35, 10)
	m, _ = m.Update(press("d"))
	if m.mode != modeNormal {
		t.Fatal("hidden removal dialog")
	}
	m.SetSize(80, 24)
	m, _ = m.Update(press("d"))
	m.SetSize(40, 11)
	if _, cmd := m.Update(press("y")); cmd != nil {
		t.Fatal("accepted invisible confirmation")
	}
}

func TestCancelImportProtectsInput(t *testing.T) {
	m := newModel(t)
	m, _ = m.Update(press("i"))
	m, _ = m.Update(press("partial"))
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !m.confirmQuit {
		t.Fatal("discarded unsaved input")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.confirmQuit || m.imp.Value() != "partial" {
		t.Fatal("lost input")
	}
}

func TestWalletExportForm(t *testing.T) {
	m := modelWithWallet(t)
	m, _ = m.Update(press("b"))
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeExport || !m.export.input.Focused() {
		t.Fatal("missing export input")
	}
	m.export.input.SetValue(t.TempDir())
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.export.step != 0 || m.export.err == "" {
		t.Fatal("accepted directory")
	}
	m.export.input.SetValue(t.TempDir() + "/new.json")
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.export.step != 1 {
		t.Fatal("missing password step")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != modeNormal || m.export.path != "" {
		t.Fatal("export state not cleared")
	}
}

func TestDeletingDefaultDoesNotRedirectAutomation(t *testing.T) {
	m := modelWithWallet(t)
	m, _ = m.Update(press("3"))
	m, _ = m.Update(press("f"))
	addr := m.current.Address
	m, _ = m.Update(deletedMsg{})
	st, err := settings.Load(m.dao)
	if err != nil || st.DefaultWallet != addr {
		t.Fatal("deletion could redirect scripts to an unrelated single wallet")
	}
}
