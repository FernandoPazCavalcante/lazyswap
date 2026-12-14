package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/FernandoPazCavalcante/lazyswap/internal/paths"
)

// SessionStatus is a short-lived, local display hint. Never use it to
// authorize a request. No arguments, addresses or credentials are shared.
type SessionStatus struct {
	Profile  string    `json:"profile"`
	Cap      float64   `json:"maxUSD"`
	Limit    float64   `json:"maxUSDTotal"`
	Reserved float64   `json:"reservedUSD"`
	Updated  time.Time `json:"updatedAt"`
}

func (s *server) snapshot() SessionStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := SessionStatus{Profile: "Assistant", Updated: time.Now()}
	if s.opts.ReadOnly {
		v.Profile = "Observer"
	}
	if s.opts.AllowTrading {
		v.Profile = "Trader"
		v.Cap = s.opts.MaxUSD
		v.Limit = s.budget()
		v.Reserved = s.spentUSD
	}
	return v
}

const statusPrefix = ".mcp-session-"

// Publish atomically. A failed heartbeat must never interrupt stdio.
func (s *server) reportSessions() func() {
	dir := paths.DataDir()
	path := ""
	publish := func() {
		data, err := json.Marshal(s.snapshot())
		if err != nil {
			return
		}
		f, err := os.CreateTemp(dir, ".status-*")
		if err != nil {
			return
		}
		if path == "" {
			path = filepath.Join(dir, statusPrefix+filepath.Base(f.Name()))
		}
		_, err = f.Write(data)
		if f.Close() != nil || err != nil || os.Rename(f.Name(), path) != nil {
			_ = os.Remove(f.Name())
		}
	}
	publish()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				publish()
			}
		}
	}()
	return func() {
		close(stop)
		<-done
		if path != "" {
			_ = os.Remove(path)
		}
	}
}

func Sessions() []SessionStatus { return sessionsAt(paths.DataDir(), time.Now()) }

func sessionsAt(dir string, now time.Time) []SessionStatus {
	rows := []SessionStatus{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), statusPrefix) || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.Size() > 1024 || info.Mode().Perm()&0077 != 0 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var row SessionStatus
		if json.Unmarshal(data, &row) != nil || now.Sub(row.Updated) > 10*time.Second || row.Updated.After(now) {
			continue
		}
		switch row.Profile {
		case "Observer", "Assistant", "Trader":
			rows = append(rows, row)
		}
	}
	return rows
}
