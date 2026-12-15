package mainscreen

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/FernandoPazCavalcante/lazyswap/internal/tui/theme"
	"github.com/FernandoPazCavalcante/lazyswap/internal/wallet"
)

type exportForm struct {
	input                    textinput.Model
	path, pass, err, address string
	step                     int
	busy                     bool
}
type exported struct{ err error }

func (m Model) startExport() (Model, tea.Cmd) {
	home, err := os.UserHomeDir()
	if err != nil {
		m.errMsg = "Cannot find your home folder."
		m.mode = modeNormal
		return m, nil
	}
	dir := filepath.Join(home, "Downloads")
	if d, e := os.Stat(dir); e != nil || !d.IsDir() {
		dir = home
	}
	field := textinput.New()
	field.Width = min(54, m.width-14)
	field.SetValue(filepath.Join(dir, "lazyswap-"+m.current.Address[:8]+"-backup.json"))
	field.CursorEnd()
	m.export = exportForm{input: field, address: m.current.Address}
	m.mode = modeExport
	cmd := m.export.input.Focus()
	return m, cmd
}

func (f exportForm) body() string {
	if f.busy {
		return theme.Loading("Encrypting backup")
	}
	if f.step == 4 {
		return "✓ Encrypted backup saved   /   " + shortAddr(f.address) + "\n\nSaved to\n" + f.path + "\n\nStore your password separately.\nVerify the file after copying it to secure storage.\n\n[Enter] Done"
	}
	labels := []string{"Choose a new file. Existing files are protected.", "Enter your local LazySwap password.", fmt.Sprintf("New backup file password (%d+ characters)", wallet.MinKeystorePassphrase), "Repeat the backup file password."}
	return shortAddr(f.address) + "\n\n" + labels[f.step] + "\n" + f.input.View() + "\n" + f.err + "\n\nEnter Continue   Esc Cancel"
}

func retryExport(f exportForm, err error) exportForm {
	f.busy = false
	f.pass = ""
	f.step = 0
	f.input.EchoMode = textinput.EchoNormal
	f.input.SetValue(f.path)
	f.input.CursorEnd()
	f.err = "Cannot write here. Choose a different file or folder."
	if errors.Is(err, wallet.ErrInvalidPassword) {
		f.step = 1
		f.input.SetValue("")
		f.input.EchoMode = textinput.EchoPassword
		f.err = "Incorrect local password. Try again."
	}
	return f
}

func (m Model) exportUpdate(msg tea.Msg) (Model, tea.Cmd) {
	f := &m.export
	if f.busy {
		return m, nil
	}
	k, ok := msg.(tea.KeyMsg)
	if ok && (k.Type == tea.KeyEsc || f.step == 4) {
		m.mode = modeNormal
		m.export = exportForm{}
		return m, nil
	}
	if ok && k.Type == tea.KeyEnter {
		cmd := f.submit(m.dao, m.svc)
		return m, cmd
	}
	if ok {
		f.err = ""
	}
	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return m, cmd
}

func (f *exportForm) submit(dao *wallet.DAO, svc *wallet.Service) tea.Cmd {
	value := f.input.Value()
	switch f.step {
	case 0:
		if strings.HasPrefix(value, "~/") {
			home, _ := os.UserHomeDir()
			value = filepath.Join(home, value[2:])
		}
		path, err := filepath.Abs(value)
		if err != nil || strings.TrimSpace(value) == "" {
			f.err = "Enter a file path."
			return nil
		}
		if d, e := os.Stat(filepath.Dir(path)); e != nil || !d.IsDir() {
			f.err = "Folder unavailable. Choose an existing folder."
			return nil
		}
		if _, e := os.Lstat(path); !errors.Is(e, os.ErrNotExist) {
			f.err = "Choose a new file name."
			return nil
		}
		f.path = path
		f.input.EchoMode = textinput.EchoPassword
		f.input.EchoCharacter = '*'
	case 1:
		if _, err := wallet.Unlock(dao, value); err != nil {
			f.err = "Could not unlock. Check your local password."
			f.input.SetValue("")
			return nil
		}
	case 2:
		if len(value) < wallet.MinKeystorePassphrase {
			f.err = "Password too short. Try again."
			f.input.SetValue("")
			return nil
		}
		f.pass = value
	case 3:
		if value != f.pass {
			f.pass = ""
			f.step = 2
			f.input.SetValue("")
			f.err = "Passwords differ. Enter a new backup password."
			return nil
		}
		f.pass = ""
		f.busy = true
		f.input.SetValue("")
		address, path := f.address, f.path
		return func() tea.Msg { return exported{svc.ExportKeystore(address, value, path)} }
	}
	f.err = ""
	f.input.SetValue("")
	f.step++
	return nil
}
