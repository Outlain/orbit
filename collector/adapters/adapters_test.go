package adapters

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Outlain/orbit/shared"
)

var (
	tipA   = strings.Repeat("a", 64)
	tipB   = strings.Repeat("b", 64)
	tipC   = strings.Repeat("c", 64)
	token  = rand.Text()
	hidden = rand.Text()
)

type responder func(method string, params any) any

func mock(t *testing.T, fn responder) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Error("unexpected HTTP method")
			http.Error(w, "method", 405)
			return
		}
		var msg obj
		if json.NewDecoder(r.Body).Decode(&msg) != nil {
			t.Error("missing body")
			return
		}
		method := str(msg["method"])
		plain := r.URL.Path != "/" && r.URL.Path != "/json_rpc"
		if plain {
			method = r.URL.Path
		}
		result := fn(method, msg["params"])
		if !plain {
			result = obj{"result": result}
		}
		if err := json.NewEncoder(w).Encode(result); err != nil {
			t.Error("bad mock response")
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}
func fixture(t *testing.T, c Config) *Adapter {
	t.Helper()
	a, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.client.CloseIdleConnections)
	return a
}
func read(t *testing.T, a *Adapter, session string) obj {
	t.Helper()
	data, err := a.Sample(t.Context(), "test", session)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{token, hidden, net.IPv4(127, 0, 0, 1).String(), net.IPv6loopback.String(), a.cfg.URL} {
		if strings.Contains(string(raw), private) {
			t.Fatal("exposed private information")
		}
	}
	if err := shared.Validate(raw); err != nil {
		t.Fatal(err)
	}
	return data
}
func item(d obj, i int) obj { return object(object(d["peers"])["items"].([]any)[i]) }

func TestBitcoin(t *testing.T) {
	var peerCalls, healthCalls, blocks atomic.Int32
	var reset, replace atomic.Bool
	srv := mock(t, func(method string, params any) any {
		switch method {
		case "getpeerinfo":
			peerCalls.Add(1)
			rx := uint64(18446744073709551615)
			if reset.Load() {
				rx = 1
			}
			return []any{
				obj{"id": 7, "conntime": 100, "bytesrecv": rx, "bytessent": 112, "pingtime": 0.012, "inbound": false, "network": "ipv4", "addr": net.IPv4(127, 0, 0, 1).String()},
				obj{"id": 8, "conntime": 100, "network": "onion", "addr": hidden, "inbound": true},
				obj{"id": 9, "network": "i2p", "addr": hidden},
			}
		case "getblockchaininfo":
			healthCalls.Add(1)
			tip := tipA
			if replace.Load() {
				tip = tipC
			}
			return obj{"chain": "main", "verificationprogress": 0.8, "headers": 25, "blocks": 1, "size_on_disk": 98765, "bestblockhash": tip, "initialblockdownload": true, "pruned": false}
		case "getnetworkinfo":
			return obj{"version": 310000, "subversion": hidden, "connections": 3}
		case "uptime":
			return 90
		case "getnettotals":
			return obj{"totalbytesrecv": 123456789012345678, "totalbytessent": 19}
		case "getmempoolinfo":
			return obj{"size": 7, "bytes": 42, "usage": 99}
		case "estimatesmartfee":
			return obj{"feerate": 0.00002, "blocks": 6}
		case "getblock":
			blocks.Add(1)
			values := params.([]any)
			if values[1] != float64(1) {
				t.Error("unexpected block verbosity")
			}
			if values[0] == tipB {
				return obj{"hash": tipB, "height": 0, "time": 44}
			}
			return obj{"hash": values[0], "height": 1, "previousblockhash": tipB, "time": 77, "nTx": 109, "weight": 4, "tx": []string{hidden}}
		default:
			t.Errorf("unexpected method %s", method)
			return nil
		}
	})
	a := fixture(t, Config{Coin: "BTC", URL: srv.URL})
	first := read(t, a, "one")
	peer := item(first, 0)
	if peer["ip"] != nil || peer["rx_bytes"] != "18446744073709551615" || peer["direction"] != "outbound" || peer["latency_ms"] != float64(12) || item(first, 1)["network"] != "tor" || item(first, 2)["network"] != "i2p" {
		t.Fatal("BTC peer translation")
	}
	if object(first["traffic"])["rx_bytes"] != "123456789012345678" || object(first["metrics"])["fee_sat_vb"] != float64(2) || object(first["chain"])["state"] != "syncing" {
		t.Fatal("BTC status translation")
	}
	if len(first["recent"].([]obj)) != 2 || item(read(t, a, "one"), 0)["id"] != peer["id"] {
		t.Fatal("history or alias discontinuity")
	}
	if peerCalls.Load() != 2 || healthCalls.Load() != 1 || blocks.Load() != 2 {
		t.Fatal("slow calls in fast loop")
	}
	reset.Store(true)
	if item(read(t, a, "one"), 0)["id"] == peer["id"] {
		t.Fatal("counter reset did not change alias")
	}
	replace.Store(true)
	a.refresh = time.Time{}
	revised := read(t, a, "one")
	if revised["recent"].([]obj)[0]["hash"] != tipC || blocks.Load() != 3 {
		t.Fatal("same-height tip replacement or cache error")
	}
	if item(read(t, a, "two"), 0)["id"] == item(revised, 0)["id"] {
		t.Fatal("alias survived reconnect")
	}
	srv.Close()
	if _, err := a.Sample(t.Context(), "test", "two"); err == nil {
		t.Fatal("offline node returned cached data")
	}
}

func TestMoneroAndMining(t *testing.T) {
	srv := mock(t, func(method string, _ any) any {
		switch method {
		case "get_connections":
			return obj{"connections": []any{
				obj{"connection_id": hidden, "address_type": 3, "address": hidden, "incoming": true, "live_time": 12, "recv_count": 932, "send_count": 41},
				obj{"connection_id": "two", "address_type": 4, "address": hidden},
				obj{"connection_id": "three", "address_type": 2, "address": "[" + net.IPv6loopback.String() + "]:100"},
			}}
		case "get_info":
			return obj{"version": "v18", "nettype": "mainnet", "height": 2, "top_block_hash": tipA, "target_height": 4, "synchronized": false, "start_time": time.Now().Unix() - 75, "database_size": 1234, "tx_pool_size": 34}
		case "/get_net_stats":
			return obj{"status": "OK", "total_bytes_in": 1234, "total_bytes_out": 23}
		case "/mining_status":
			return obj{"status": "OK", "active": false, "speed": 0, "threads_count": 0, "address": hidden}
		case "get_block_headers_range":
			return obj{"headers": []obj{
				{"height": 0, "hash": tipB, "timestamp": 60},
				{"height": 1, "hash": tipC, "orphan_status": true},
				{"height": 1, "hash": tipA, "prev_hash": tipB, "timestamp": 80, "num_txes": 5, "block_weight": 91},
			}}
		default:
			t.Errorf("unexpected method %s", method)
			return nil
		}
	})
	miner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/2/summary" || r.Method != "GET" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("wrong miner request")
			return
		}
		json.NewEncoder(w).Encode(obj{"version": "test", "hashrate": obj{"total": []any{20.5, 23, nil}}, "connection": obj{"accepted": 77, "rejected": 0, "pool": hidden}, "worker_id": hidden})
	}))
	defer miner.Close()
	dir := t.TempDir()
	file := filepath.Join(dir, "stratum")
	tokenFile := filepath.Join(dir, "token")
	if err := os.WriteFile(file, []byte(fmt.Sprintf(`{"workers":["%s"],"wallet":"%s","shares_found":10,"connections":1,"hashrate_15m":700}`, hidden, hidden)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokenFile, []byte(token+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	a := fixture(t, Config{Coin: "XMR", URL: srv.URL + "/json_rpc", XMRigURL: miner.URL, XMRigTokenFile: tokenFile, P2PoolFile: file})
	d := read(t, a, "a")
	chain := object(d["chain"])
	if chain["height"] != int64(1) || chain["progress"] != 0.5 || chain["storage_bytes"] != "1234" || object(d["traffic"])["tx_bytes"] != "23" || len(d["recent"].([]obj)) != 2 {
		t.Fatal("bad Monero height, sync, bytes or history")
	}
	if item(d, 0)["network"] != "i2p" || item(d, 1)["network"] != "tor" || item(d, 2)["network"] != "ipv6" || item(d, 0)["rx_bytes"] != "932" {
		t.Fatal("bad Monero peer translation")
	}
	m := object(d["mining"])
	if object(m["builtin"])["active"] != false || object(m["xmrig"])["hashrate_10s"] != 20.5 || object(m["p2pool"])["shares_found"] != int64(10) {
		t.Fatal("bad mining status")
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(file, old, old); err != nil {
		t.Fatal(err)
	}
	if p2pool(file)["state"] != "stale" {
		t.Fatal("accepted stale P2Pool file")
	}
	miner.Close()
	a.refresh = time.Time{}
	m = object(read(t, a, "a")["mining"])
	if m["xmrig"] != nil || object(m["p2pool"])["state"] != "stale" {
		t.Fatal("unavailable mining data persisted")
	}
}

func TestLedger(t *testing.T) {
	var denied, closed atomic.Bool
	srv := mock(t, func(method string, p any) any {
		switch method {
		case "server_info":
			info := obj{"build_version": "test", "peers": 1, "validation_quorum": 30, "complete_ledgers": "1-25", "server_state": "full", "network_id": 0, "last_close": obj{"converge_time_s": 2.5, "proposers": 30}}
			if !closed.Load() {
				info["validated_ledger"] = obj{"seq": 25, "hash": tipA, "age": 1, "base_fee_xrp": 0.00001}
			} else {
				info["closed_ledger"] = obj{"seq": 26, "hash": tipC}
			}
			return obj{"info": info}
		case "validators":
			return obj{"trusted_validator_keys": []string{hidden}}
		case "ledger":
			args := object(p.([]any)[0])
			if args["ledger_hash"] == tipB {
				return obj{"validated": false, "ledger": obj{"ledger_index": 24, "ledger_hash": tipB}}
			}
			return obj{"validated": true, "ledger": obj{"ledger_index": "25", "ledger_hash": tipA, "close_time": 60, "parent_hash": tipB, "transactions": []string{hidden}}}
		case "peers":
			if denied.Load() {
				return obj{"status": "error", "error": "noPermission", "error_message": hidden}
			}
			return obj{"peers": []obj{{"address": net.IPv4(127, 0, 0, 1).String(), "public_key": hidden, "inbound": true, "latency": 18, "metrics": obj{"total_bytes_recv": "100", "total_bytes_sent": "120"}}}}
		default:
			t.Errorf("unexpected method %s", method)
			return nil
		}
	})
	a := fixture(t, Config{Coin: "XRP", URL: srv.URL})
	d := read(t, a, "a")
	metrics := object(d["metrics"])
	if object(d["chain"])["tip_time"] != "2000-01-01T00:01:00Z" || len(d["recent"].([]obj)) != 1 || metrics["base_fee_xrp"] != "0.00001" || metrics["trusted_validators"] != 1 || item(d, 0)["tx_bytes"] != "120" {
		t.Fatal("bad validated ledger or peer mapping")
	}
	denied.Store(true)
	closed.Store(true)
	d = read(t, a, "a")
	peers := object(d["peers"])
	if peers["total"] != int64(1) || peers["detail"] != "unavailable" || peers["items"] != nil || object(d["chain"])["height"] != nil {
		t.Fatal("unvalidated ledger or unauthorized peers displayed")
	}
}

func TestTransportBoundaries(t *testing.T) {
	for _, bad := range []string{"http://example.invalid", "http://localhost/?secret", "http://" + hidden + "@localhost", "http://localhost/commands", "file://localhost"} {
		if _, err := New(Config{Coin: "BTC", URL: bad}); err == nil {
			t.Error("accepted a forbidden URL")
		}
	}
	var count atomic.Int32
	redirected := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { count.Add(1) }))
	defer redirected.Close()
	dir := t.TempDir()
	cookie := filepath.Join(dir, "cookie")
	var want atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "test" || p != want.Load() {
			t.Error("expected current credentials")
		}
		http.Redirect(w, r, redirected.URL, 307)
	}))
	defer srv.Close()
	a := fixture(t, Config{Coin: "BTC", URL: srv.URL, CookieFile: cookie})
	for range 2 {
		credential := rand.Text()
		want.Store(credential)
		if err := os.WriteFile(cookie, []byte("test:"+credential), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Sample(t.Context(), "test", "a"); err == nil {
			t.Error("accepted redirect")
		}
	}
	if count.Load() != 0 {
		t.Fatal("credential request followed redirect")
	}
}

func TestNetworkFiltering(t *testing.T) {
	for _, p := range [][4]byte{{10}, {127}, {100, 64}, {192, 168}, {198, 18}, {169, 254}, {198, 51, 100}, {224}} {
		if PublicIP(netip.AddrFrom4(p)) {
			t.Error("accepted special use address")
		}
	}
	if PublicIP(netip.IPv6Loopback()) || PublicIP(netip.AddrFrom16([16]byte{0xfc})) {
		t.Fatal("accepted non-public IPv6")
	}
	if !PublicIP(netip.AddrFrom4([4]byte{5, 9, 8, 7})) {
		t.Fatal("rejected routable address")
	}
}

func TestDiskScope(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if directoryBytes(dir) != "6" || directoryBytes(filepath.Join(dir, "link")) != nil || directoryBytes("/") != nil {
		t.Fatal("unsafe measurement")
	}
}
