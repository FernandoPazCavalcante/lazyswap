package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/FernandoPazCavalcante/lazyswap/internal/api"
	"github.com/FernandoPazCavalcante/lazyswap/internal/chain"
	"github.com/FernandoPazCavalcante/lazyswap/internal/testrpc"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func mockHTTP(t *testing.T, transport testTransport) {
	t.Helper()
	prev := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() { http.DefaultTransport = prev })
}
func reply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func fakeAlerts(t *testing.T, key string, routes map[string]string) {
	t.Helper()
	t.Setenv("LAZYSWAP_API_URL", "https://fixture.invalid")
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		defer func() {
			if r.Body != nil {
				_ = r.Body.Close()
			}
		}()
		route := r.Method + " " + r.URL.Path
		data, ok := routes[route]
		if !ok || r.URL.Host != "fixture.invalid" {
			t.Errorf("unexpected alert request %s", route)
			return nil, fmt.Errorf("unexpected route")
		}
		want := "Bearer " + key
		if route == "POST /api/v1/auth/register" {
			want = ""
		}
		if r.Header.Get("Authorization") != want {
			t.Error("wrong alert credentials")
		}
		if route == "POST /api/v1/watchlist" {
			var req api.AddWatchRequest
			if json.NewDecoder(r.Body).Decode(&req) != nil || req.TokenSymbol != "USDT" || req.ChainKey != "bsc" || req.ThresholdPercent != 2.5 || req.Direction != "down" || req.TokenAddress == "" {
				t.Errorf("incorrect watch request %+v", req)
			}
		}
		return reply(data), nil
	})
}

func TestAlertRegistrationAndLifecycle(t *testing.T) {
	dao := tempDAO(t)
	const key = "private-test-api-key"
	routes := map[string]string{
		"POST /api/v1/auth/register":                        `{"success":true,"data":{"id":"user","apiKey":"private-test-api-key"}}`,
		"GET /api/v1/auth/me":                               `{"success":true,"data":{"telegramLinked":true}}`,
		"POST /api/v1/notifications/channels/telegram":      `{"success":true,"data":{"deepLink":"https://fixture.invalid/link","expiresAt":"2030-01-01"}}`,
		"POST /api/v1/notifications/channels/telegram/test": `{"success":true}`,
		"POST /api/v1/watchlist":                            `{"success":true,"data":{"id":"w1"}}`,
		"GET /api/v1/watchlist":                             `{"success":true,"data":[{"id":"w1","tokenSymbol":"USDT","chainKey":"bsc","thresholdPct":2.5,"direction":"down"}]}`,
		"DELETE /api/v1/watchlist/w1":                       `{"success":true}`,
	}
	fakeAlerts(t, key, routes)
	for _, tc := range []struct {
		cmd    string
		code   int
		marker string
	}{
		{"alerts", 0, "Price notifications"}, {"alerts list", 1, "register"},
		{"alerts register", 0, "created"}, {"alerts register", 1, "Already registered"},
		{"alerts status", 0, "linked: true"}, {"alerts status --json", 0, `"telegramLinked":true`},
		{"alerts link", 0, "2030-01-01"}, {"alerts link --json", 0, "fixture.invalid/link"},
		{"alerts test", 1, "help alerts"}, {"alerts test --yes", 0, "Test accepted"},
		{"alerts add --token USDT --change 2.5 --direction down", 0, "Added w1"},
		{"alerts add --token USDT --change 2.5 --direction down --json", 0, `"id":"w1"`},
		{"alerts list", 0, "USDT  down  2.5%  bsc"}, {"alerts list --json", 0, `"thresholdPct":2.5`},
		{"alerts remove --id w1 --yes --json", 0, `"removed":"w1"`}, {"alerts remove --id w1 --yes", 0, "Removed w1"},
	} {
		out := expectCLI(t, tc.code, tc.marker, strings.Fields(tc.cmd)...)
		if strings.Contains(out, key) {
			t.Fatal("API key printed")
		}
		if strings.Contains(tc.cmd, "--json") && !json.Valid([]byte(out)) {
			t.Fatalf("bad JSON from %q", tc.cmd)
		}
	}
	if saved, ok, err := dao.GetConfig("monitor_api_key"); err != nil || !ok || saved != key {
		t.Fatal("alert registration did not persist")
	}
	routes["GET /api/v1/watchlist"] = `{"success":true,"data":[]}`
	expectCLI(t, 0, "No alerts", "alerts", "list")
}

func TestInvalidAlertRequestsStayLocal(t *testing.T) {
	dao := tempDAO(t)
	if err := dao.SetConfig("monitor_api_key", "fixture"); err != nil {
		t.Fatal(err)
	}
	fakeAlerts(t, "fixture", nil)
	for _, args := range []string{"remove --id w1", "remove --yes --id ../all", "remove --yes --id a%2Fb", "test --yes extra", "add --token BNB", "add --change NaN", "add --change 0", "add --change 101", "add --direction wrong", "add --chain unknown", "add --token unknown"} {
		expectCLI(t, 1, "lazyswap:", strings.Fields("alerts "+args)...)
	}
}

func TestAlertFailuresAreActionable(t *testing.T) {
	dao := tempDAO(t)
	routes := map[string]string{}
	fakeAlerts(t, "fixture", routes)
	for _, tc := range []struct{ args, route, code, hint string }{
		{"register", "POST /api/v1/auth/register", "RATE_LIMIT", "wait a minute"},
		{"status", "GET /api/v1/auth/me", "UNAUTHORIZED", "account key"},
		{"link", "POST /api/v1/notifications/channels/telegram", "UNAVAILABLE", "Telegram unavailable"},
		{"test --yes", "POST /api/v1/notifications/channels/telegram/test", "DELIVERY_FAILED", "confirm delivery"},
		{"add --token USDT --direction down --change 2.5", "POST /api/v1/watchlist", "LIMIT_REACHED", "Alert limit"},
		{"remove --id w1 --yes", "DELETE /api/v1/watchlist/w1", "VALIDATION", "percentage"},
		{"list", "GET /api/v1/watchlist", "OTHER", "connection"},
	} {
		routes[tc.route] = fmt.Sprintf(`{"success":false,"error":{"code":%q,"message":"private"}}`, tc.code)
		expectCLI(t, 1, tc.hint, strings.Fields("alerts "+tc.args)...)
		if tc.args == "register" {
			if _, ok, _ := dao.GetConfig("monitor_api_key"); ok {
				t.Fatal("persisted failed registration")
			}
			if err := dao.SetConfig("monitor_api_key", "fixture"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestBitcoinQuoteOnlyDoesNotBroadcast(t *testing.T) {
	rpc := testrpc.New()
	t.Cleanup(rpc.Close)
	t.Setenv("LAZYSWAP_RPC_URL", rpc.URL)
	seedEncryptedWallet(t)
	base := http.DefaultTransport
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Scheme+"://"+r.URL.Host == rpc.URL {
			return base.RoundTrip(r)
		}
		if r.URL.Host != "li.quest" || r.URL.Path != "/v1/advanced/routes" {
			return nil, fmt.Errorf("unexpected provider request")
		}
		var req struct{ FromAmount string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		_ = r.Body.Close()
		return reply(fmt.Sprintf(`{"routes":[{"fromChainId":%d,"toChainId":20000000000001,"fromAmount":%q,"toAmount":"345","toAmountMin":"340","toToken":{"symbol":"BTC","decimals":8},"steps":[{"tool":"fixture"}]}]}`, chain.Get("bsc").ChainID, req.FromAmount)), nil
	})
	expectCLI(t, 0, "BTC address required", "btc", "quote", "10", "BNB")
	out := expectCLI(t, 0, `"quoteOnly":true`, "btc", "quote", "10", "BNB", "--json")
	if !json.Valid([]byte(out)) || !strings.Contains(out, `"estimatedOutputSats":345`) {
		t.Fatal("missing BTC estimate")
	}
	expectCLI(t, 1, "No estimates", "btc", "quote", "0", "BNB")
	if rpc.TxCount != 0 {
		t.Fatal("estimate sent a transaction")
	}
}
