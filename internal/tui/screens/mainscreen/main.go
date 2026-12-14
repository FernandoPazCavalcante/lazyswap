// Package mainscreen owns the post-login layout: wallet panel (left) +
// tokens panel (right), plus overlay routing for create / delete / import.
package mainscreen

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/api"
	"github.com/FernandoPazCavalcante/lazyswap/internal/applog"
	"github.com/FernandoPazCavalcante/lazyswap/internal/balance"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/safety"
	"github.com/FernandoPazCavalcante/lazyswap/internal/settings"
	"github.com/FernandoPazCavalcante/lazyswap/internal/swap"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/importoverlay"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/seedoverlay"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/overlays/swapoverlay"
	alertspanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/alerts"
	settingspanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/settings"
	swapbtcpanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/swapbtc"
	tokenspanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/tokens"
	walletpanel "github.com/FernandoPazCavalcante/lazyswap/internal/tui/panels/wallet"
	walletpkg "github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

type mode int

const (
	modeNormal mode = iota
	modeConfirmCreate
	modeConfirmDelete
	modeImport
	modeSwap
	modeWalletQR
	modeSeed
	modeSetup
	modeHelp
	modeBackup
	modeExport
	modeReset
	modeAlertForm
)

type focused int

const (
	focusLeft focused = iota
	focusRight
)

// tab identifies a right-panel tab. Values match the number key that selects
// the tab and the labels in src/tui/panels/right-panel.ts.
type tab int

const (
	tabTokens   tab = 1
	tabAlerts   tab = 2
	tabSettings tab = 3
	tabSwapBTC  tab = 4
	tabAI       tab = 5
)

// app_config keys for the price-monitor account. The API key is stored
// plaintext (it can only manage the watchlist — no funds, no wallet link).
const (
	cfgMonitorAPIKey = "monitor_api_key"
	cfgMonitorUserID = "monitor_user_id"
)

// Model owns the main-screen state machine.
type Model struct {
	dao          *walletpkg.DAO
	svc          *walletpkg.Service
	balSvc       *balance.Service
	btcProviders []swap.BTCProvider
	flowSvc      *swap.Flow
	safetySvc    *safety.Service
	monitor      *api.Monitor

	panel    walletpanel.Model
	tokens   tokenspanel.Model
	alerts   alertspanel.Model
	settings settingspanel.Model
	swapbtc  swapbtcpanel.Model
	imp      importoverlay.Model
	swap     swapoverlay.Model
	seed     seedoverlay.Model

	mode      mode
	focus     focused
	activeTab tab
	errMsg    string
	// notice is a transient confirmation (e.g. "address copied") shown in the
	// footer in place of an error. walletCopyStatus is the feedback line inside
	// the wallet QR overlay.
	notice           string
	walletCopyStatus string

	// chainKey + slippage are the authoritative swap parameters; the settings
	// tab edits them via messages, the swap flow consumes them.
	chainKey string
	slippage float64

	wallets []walletpkg.Wallet
	current *walletpkg.Wallet

	// defaultWallet is the persisted preferred wallet address (settings); the
	// wallet list selects it on load without changing the saved preference.
	defaultWallet string

	// Cache balances per wallet address so flipping wallets doesn't re-fetch.
	balanceCache                              map[string][]balance.TokenBalance
	balanceAt                                 map[string]time.Time
	balanceErr                                map[string]bool
	balanceRequest                            uint64
	swapRequest                               uint64
	setupDone, confirmQuit, switching, saving bool
	choice, aiChoice                          int
	export                                    exportForm
	alert                                     alertForm

	width, height int
}

// New constructs a main-screen model. balSvc / flowSvc may be nil — when
// either is missing the corresponding feature is disabled but the panel
// remains usable (useful for tests). dao may be nil in tests (persistence is
// then skipped). st seeds the chain, slippage, and default wallet from the
// shared, persisted settings.
func New(svc *walletpkg.Service, balSvc *balance.Service, flowSvc *swap.Flow, dao *walletpkg.DAO, st settings.Settings) Model {
	chainKey := st.ChainKey
	if chainKey == "" {
		chainKey = chain.DefaultKey
	}
	c := chain.Get(chainKey)
	monitorKey := ""
	if dao != nil {
		if v, ok, err := dao.GetConfig(cfgMonitorAPIKey); err == nil && ok {
			monitorKey = v
		}
	}
	alertsPanel := alertspanel.New()
	alertsPanel.SetRegistered(monitorKey != "")
	providers := swap.ActiveBTCProviders()
	var ids []swap.BTCProviderID
	for _, provider := range providers {
		ids = append(ids, provider.ID)
	}
	btcPanel := swapbtcpanel.New(ids...)
	btcPanel.SetNetwork(c.Name)
	return Model{
		dao:           dao,
		svc:           svc,
		balSvc:        balSvc,
		flowSvc:       flowSvc,
		safetySvc:     safety.New(),
		monitor:       api.NewMonitor("", monitorKey),
		panel:         walletpanel.New(),
		tokens:        tokenspanel.New(),
		alerts:        alertsPanel,
		settings:      settingspanel.New(st.Slippage, chainKey, c.Name),
		swapbtc:       btcPanel,
		btcProviders:  providers,
		imp:           importoverlay.New(),
		focus:         focusLeft,
		activeTab:     tabTokens,
		chainKey:      chainKey,
		slippage:      st.Slippage,
		defaultWallet: st.DefaultWallet,
		balanceAt:     map[string]time.Time{}, balanceErr: map[string]bool{}, balanceCache: make(map[string][]balance.TokenBalance),
	}
}

// ─── settings persistence ────────────────────────────────────────────────────
// Keep CLI and TUI preferences in sync. Report failures before the next action.

func (m *Model) persistSlippage(v float64) {
	if m.dao == nil {
		return
	}
	if err := settings.SetSlippage(m.dao, v); err != nil {
		m.errMsg = "Price tolerance changed only for this session. Check your data folder."
		applog.Error("persist slippage", err)
	}
}

func (m *Model) persistChain(key string) {
	if m.dao == nil {
		return
	}
	if err := settings.SetChain(m.dao, key); err != nil {
		m.errMsg = "Network changed only for this session. Check your data folder."
		applog.Error("persist chain", err)
	}
}

// Init kicks off the initial wallet load.
func (m Model) Init() tea.Cmd { return refreshWalletsCmd(m.svc) }

// footerRows is the number of rows reserved below the panels: one for the
// optional error line + one for the status bar. Kept constant so panel sizes
// don't shift when an error appears.
const footerRows = 2

// tabHeaderRows is the single row reserved at the top of the right column for
// the tab bar (mirrors right-panel.ts tabHeader).
const tabHeaderRows = 1

// SetSize lays out the inner components against the outer terminal size.
func (m *Model) SetSize(w, h int) {
	m.width, m.height = w, h
	leftW := w / 3
	if leftW < 24 {
		leftW = 24
	}
	rightW := w - leftW
	if rightW < 1 {
		rightW = 1
	}
	bodyH := h - footerRows
	if bodyH < 1 {
		bodyH = 1
	}
	rightH := bodyH - tabHeaderRows
	if rightH < 1 {
		rightH = 1
	}
	if w < 80 {
		leftW = w
		rightW = w
	}
	m.panel.SetSize(leftW, bodyH)
	m.tokens.SetSize(rightW, rightH)
	m.alerts.SetSize(rightW, rightH)
	m.settings.SetSize(rightW, rightH)
	m.swapbtc.SetSize(rightW, rightH)
	m.imp.SetSize(w, h)
	if m.mode == modeSwap {
		m.swap.SetSize(w, h)
	}
	m.seed.SetSize(w, h)
	m.applyFocusStyles()
}

func (m *Model) applyFocusStyles() {
	m.panel.SetFocused(m.focus == focusLeft)
	rightFocused := m.focus == focusRight
	m.tokens.SetFocused(rightFocused && m.activeTab == tabTokens)
	m.alerts.SetFocused(rightFocused && m.activeTab == tabAlerts)
	m.settings.SetFocused(rightFocused && m.activeTab == tabSettings)
	m.swapbtc.SetFocused(rightFocused && m.activeTab == tabSwapBTC)
}

func (m Model) chainName() string {
	if m.balSvc == nil {
		return chain.Get(m.chainKey).Name
	}
	return m.balSvc.Chain().Name
}

func shortAddr(a string) string {
	if len(a) <= 12 {
		return a
	}
	return fmt.Sprintf("%s…%s", a[:6], a[len(a)-4:])
}
