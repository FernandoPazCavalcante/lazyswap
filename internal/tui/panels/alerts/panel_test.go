package alerts

import (
	"testing"

	"github.com/FernandoPazCavalcante/lazyswap/internal/api"
)

func TestNoHiddenConfirmation(t *testing.T) {
	m := New()
	m.SetRegistered(true)
	m.SetItems([]api.WatchItem{{ID: "test"}})
	m.SetError("offline")
	m, _ = m.action("x")
	if m.Confirming() {
		t.Fatal("confirmation is hidden behind network error")
	}
}
