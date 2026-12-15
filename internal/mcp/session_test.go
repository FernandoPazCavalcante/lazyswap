package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessionRedactionAndExpiration(t *testing.T) {
	s := server{pw: "do-not-publish", opts: Options{AllowTrading: true, MaxUSD: 10, MaxUSDTotal: 30}}
	s.reserve(7)
	snapshot := s.snapshot()
	data, err := json.Marshal(snapshot)
	if err != nil || strings.Contains(string(data), s.pw) || snapshot.Reserved != 7 || snapshot.Limit != 30 || snapshot.Profile != "Trader" {
		t.Fatal("invalid session data")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, statusPrefix+"test"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if len(sessionsAt(dir, time.Now())) != 1 || len(sessionsAt(dir, snapshot.Updated.Add(time.Minute))) != 0 {
		t.Fatal("session lifetime")
	}
}
