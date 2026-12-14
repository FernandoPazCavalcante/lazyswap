// Package login implements the password-entry screen as a Bubble Tea model.
//
// Lifecycle:
//
//	First access  : enter password → confirm → derive key → persist salt + sentinel
//	Subsequent    : enter password → derive key → decrypt sentinel → verify
//
// Emits a LoginSuccessMsg carrying *crypto.Service when the user authenticates.
package login

import (
	"errors"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/FernandoPazCavalcante/lazyswap/internal/crypto"
	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

// LoginSuccessMsg is emitted to the parent when authentication completes.
type LoginSuccessMsg struct {
	Service *crypto.Service
}

// internal messages emitted by the derive/verify commands.
type (
	loginInternalSuccessMsg struct{ svc *crypto.Service }
	loginErrMsg             struct{ err error }
)

// Model owns the login screen state.
type Model struct {
	dao             *wallet.DAO
	input           textinput.Model
	isFirstAccess   bool
	awaitingConfirm bool
	firstEntry      string
	errMsg          string
	hint            string
	busy            bool
	width, height   int
}

// New constructs a login model and queries the DAO for first-access status.
func New(dao *wallet.DAO) (Model, error) {
	initialised, err := dao.IsEncryptionInitialised()
	if err != nil {
		return Model{}, err
	}

	ti := textinput.New()
	ti.EchoMode = textinput.EchoPassword
	ti.EchoCharacter = '•'
	ti.CharLimit = 128
	ti.Width = 32
	ti.Prompt = ""
	ti.Focus()

	m := Model{
		dao:           dao,
		input:         ti,
		isFirstAccess: !initialised,
	}
	m.hint = m.defaultHint()
	return m, nil
}

func (m Model) Init() tea.Cmd { return textinput.Blink }

// IsFirstAccess is exported for callers that need to render different
// surrounding chrome (e.g. a "Create a password" banner).
func (m Model) IsFirstAccess() bool { return m.isFirstAccess }

// AwaitingConfirm reports whether the user has entered the first password and
// is on the confirmation step.
func (m Model) AwaitingConfirm() bool { return m.awaitingConfirm }

// ErrMsg is the last user-facing error string, or "".
func (m Model) ErrMsg() string { return m.errMsg }

// Update processes a single message.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case loginInternalSuccessMsg:
		// Re-emit as the public message for the parent to consume.
		svc := msg.svc
		return m, func() tea.Msg { return LoginSuccessMsg{Service: svc} }

	case loginErrMsg:
		m.busy = false
		m.errMsg = msg.err.Error()
		m.input.SetValue("")
		return m, nil

	case tea.KeyMsg:
		if m.busy {
			return m, nil
		}
		switch msg.Type {
		case tea.KeyEnter:
			return m.submit()
		case tea.KeyEsc:
			if m.isFirstAccess && m.awaitingConfirm {
				m.resetConfirm()
				return m, nil
			}
		}
	}

	if m.busy {
		return m, nil
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	m.errMsg = "" // clear stale error when user resumes typing
	return m, cmd
}

// View renders the centered login layout.
func (m Model) View() string {
	title, lead := "Unlock wallet", "Welcome back."
	if m.isFirstAccess {
		title, lead = "01 / 03   Create a local password", "On-chain trading. Powered by you."
	}
	if m.awaitingConfirm {
		title, lead = "02 / 03   Repeat your password", "Enter the same password to continue."
	}
	logo := theme.RenderLogo()
	if m.height < 22 || m.width < 62 {
		logo = theme.Brand()
	}
	feedback := theme.Dim().Render(m.hint)
	if m.errMsg != "" {
		feedback = theme.Error().Render("! " + m.errMsg)
	}
	if m.busy {
		feedback = theme.Loading("Unlocking your wallet")
	}
	body := lead + "\n\n> " + m.input.View() + "\n" + feedback
	if m.height >= 20 {
		body += "\n\n" + theme.Dim().Render("Your password protects this device.\nBack up recovery words separately.")
	}
	w := min(60, max(32, m.width-2))
	box := theme.Box(w, lipgloss.Height(lipgloss.NewStyle().Width(w-4).Render(body))+4, title, "\n"+body, true)
	content := lipgloss.JoinVertical(lipgloss.Center, logo, "", box, "", theme.Text().Foreground(theme.Amber).Render("! BETA   Test wallets only. No real funds."), theme.Dim().Render("[Enter] Continue     [Ctrl+C] Quit"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func (m *Model) resetConfirm() {
	m.awaitingConfirm = false
	m.firstEntry = ""
	m.hint = m.defaultHint()
	m.input.SetValue("")
}

func (m Model) defaultHint() string {
	if m.isFirstAccess {
		return "Create a local password (8+ chars, A-Z a-z 0-9)"
	}
	return "Enter password"
}

func (m Model) submit() (Model, tea.Cmd) {
	pw := m.input.Value()
	m.input.SetValue("")
	m.errMsg = ""

	if m.isFirstAccess && !m.awaitingConfirm {
		if errStr := ValidatePassword(pw); errStr != "" {
			m.errMsg = errStr
			return m, nil
		}
		m.firstEntry = pw
		m.awaitingConfirm = true
		m.hint = "Confirm password"
		return m, nil
	}

	if m.isFirstAccess && m.awaitingConfirm {
		if pw != m.firstEntry {
			m.resetConfirm()
			m.errMsg = "Passwords do not match. Please try again."
			return m, nil
		}
		m.busy = true
		return m, deriveAndInitCmd(m.dao, pw)
	}

	// Subsequent login.
	m.busy = true
	return m, deriveAndVerifyCmd(m.dao, pw)
}

func deriveAndInitCmd(dao *wallet.DAO, pw string) tea.Cmd {
	return func() tea.Msg {
		svc, err := wallet.Initialize(dao, pw)
		if err != nil {
			return loginErrMsg{err}
		}
		return loginInternalSuccessMsg{svc}
	}
}

func deriveAndVerifyCmd(dao *wallet.DAO, pw string) tea.Cmd {
	return func() tea.Msg {
		svc, err := wallet.Unlock(dao, pw)
		if err != nil {
			if errors.Is(err, wallet.ErrInvalidPassword) {
				return loginErrMsg{errors.New("invalid password — try again")}
			}
			return loginErrMsg{err}
		}
		return loginInternalSuccessMsg{svc}
	}
}
