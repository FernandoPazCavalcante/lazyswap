package mcp

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAdvertisedAgentPermissions(t *testing.T) {
	for _, tc := range []struct {
		profile string
		opts    Options
		extra   []string
	}{
		{"observer", Options{ReadOnly: true}, nil},
		{"assistant", Options{}, []string{"set_settings"}},
		{"trader", Options{AllowTrading: true, MaxUSD: 10}, []string{"set_settings", "swap_execute"}},
	} {
		t.Run(tc.profile, func(t *testing.T) {
			s := newTestServer(t, tc.opts)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			srv := sdk.NewServer(&sdk.Implementation{Name: "test-server", Version: "1"}, nil)
			s.register(srv)
			client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil)
			a, b := sdk.NewInMemoryTransports()
			peer, err := srv.Connect(ctx, a, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = peer.Close() }()
			session, err := client.Connect(ctx, b, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = session.Close() }()
			var names []string
			for tool, err := range session.Tools(ctx, nil) {
				if err != nil {
					t.Fatal(err)
				}
				names = append(names, tool.Name)
				if tc.opts.ReadOnly && (tool.Annotations == nil || !tool.Annotations.ReadOnlyHint) {
					t.Errorf("%s lacks read-only hint", tool.Name)
				}
			}
			want := append([]string{"get_balances", "get_settings", "get_wallets", "list_chains", "swap_quote"}, tc.extra...)
			slices.Sort(names)
			slices.Sort(want)
			if !slices.Equal(names, want) {
				t.Fatalf("got %v, want %v", names, want)
			}
		})
	}
}

func TestSessionPublishedOnlyWhileServing(t *testing.T) {
	s := newTestServer(t, Options{ReadOnly: true})
	stop := s.reportSessions()
	rows := Sessions()
	stop()
	if len(rows) != 1 || rows[0].Profile != "Observer" || rows[0].Limit != 0 {
		t.Fatalf("unexpected sessions: %+v", rows)
	}
	if len(Sessions()) != 0 {
		t.Fatal("session survived disconnect")
	}
}

func TestObserverServerClosesOnEOF(t *testing.T) {
	newTestServer(t, Options{})
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdin
	os.Stdin = input
	defer func() { os.Stdin = previous; _ = input.Close() }()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := Run(ctx, Options{ReadOnly: true}); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil || len(Sessions()) > 0 {
		t.Fatal("server did not exit cleanly on EOF")
	}
}
