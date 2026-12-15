package wallet

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/keystore"
)

func TestCreateWithBackup(t *testing.T) {
	svc := newSvc(t)
	path := filepath.Join(t.TempDir(), "new.json")
	const pw = "test-backup-pass"
	addr, err := svc.CreateWithBackup(pw, path)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	k, err := keystore.DecryptKey(b, pw)
	if err != nil || !strings.EqualFold(k.Address.Hex(), addr) {
		t.Fatal("backup does not match")
	}
	if _, err := svc.CreateWithBackup(pw, path); err == nil {
		t.Fatal("overwrote backup")
	}
	rows, err := svc.FetchAll()
	if err != nil || len(rows) != 1 || rows[0].Address != addr {
		t.Fatal("wallet stored without backup")
	}
}

func TestInitializeAndUnlock(t *testing.T) {
	dao, err := OpenAt(filepath.Join(t.TempDir(), "wallets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dao.Close() }()
	const password = "LocalFixture12"
	if _, err := Unlock(dao, password); !errors.Is(err, ErrNotInitialised) {
		t.Fatalf("empty store: %v", err)
	}
	original, err := Initialize(dao, password)
	if err != nil {
		t.Fatal(err)
	}
	ciphertext, err := original.Encrypt("fixture")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(dao, "Replacement23"); err == nil {
		t.Fatal("reinitialized existing store")
	}
	if _, err := Unlock(dao, "Replacement23"); !errors.Is(err, ErrInvalidPassword) {
		t.Fatalf("invalid password: %v", err)
	}
	reopened, err := Unlock(dao, password)
	if err != nil {
		t.Fatal(err)
	}
	if value, err := reopened.Decrypt(ciphertext); err != nil || value != "fixture" {
		t.Fatal("lost original key")
	}
}

func TestUnlockIncompleteStore(t *testing.T) {
	dao, err := OpenAt(filepath.Join(t.TempDir(), "wallets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dao.Close() }()
	if err := dao.SetSalt("not-hex"); err != nil {
		t.Fatal(err)
	}
	if _, err := Unlock(dao, "fixture"); err == nil {
		t.Fatal("accepted invalid salt")
	}
	if err := dao.SetSalt(strings.Repeat("01", 16)); err != nil {
		t.Fatal(err)
	}
	if _, err := Unlock(dao, "fixture"); !errors.Is(err, ErrNotInitialised) {
		t.Fatalf("missing sentinel: %v", err)
	}
}
