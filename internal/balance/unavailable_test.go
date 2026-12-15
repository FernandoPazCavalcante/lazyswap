package balance

import (
	"context"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestOfflineIsNotZero(t *testing.T) {
	t.Setenv("LAZYSWAP_RPC_URL", "http://127.0.0.1:1")
	svc, err := New("bsc")
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = svc.FetchAll(ctx, common.Address{}.Hex(), ""); err == nil {
		t.Fatal("invented a balance")
	}
}
