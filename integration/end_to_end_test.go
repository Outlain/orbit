// Package integration exercises the release binaries on loopback. The only
// replacements are synthetic RPC servers standing in for blockchain daemons.
package integration

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type object = map[string]any

func rpcFixture(t *testing.T, private string, peers int) *httptest.Server {
	var ticks atomic.Uint64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in object
		if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&in) != nil {
			w.WriteHeader(400)
			return
		}
		// Change every connection in both directions for the optional load trial.
		peerList := func() []object {
			list := make([]object, peers)
			for i := range list {
				id := private + strconv.Itoa(i)
				rx, tx := ticks.Add(7), ticks.Add(13)
				switch in["method"] {
				case "getpeerinfo":
					list[i] = object{"id": i + 1, "network": "onion", "addr": id, "bytesrecv": rx, "bytessent": tx, "inbound": true}
				case "get_connections":
					list[i] = object{"connection_id": id, "address_type": 3, "recv_count": rx, "send_count": tx, "incoming": true}
				case "peers":
					list[i] = object{"public_key": id, "inbound": true, "metrics": object{"total_bytes_recv": rx, "total_bytes_sent": tx}}
				}
			}
			return list
		}
		var v any = object{}
		switch in["method"] {
		case "getpeerinfo":
			v = peerList()
		case "getblockchaininfo":
			v = object{"chain": "main", "blocks": 71, "headers": 71, "initialblockdownload": false}
		case "get_connections":
			v = object{"connections": peerList()}
		case "get_info":
			v = object{"height": 72, "synchronized": true, "nettype": "mainnet"}
		case "peers":
			v = object{"peers": peerList()}
		case "server_info":
			v = object{"info": object{"server_state": "full", "validated_ledger": object{"seq": 71}}}
		}
		if r.URL.Path == "/get_net_stats" || r.URL.Path == "/mining_status" {
			v = object{"status": "OK"}
		} else {
			v = object{"result": v}
		}
		json.NewEncoder(w).Encode(v)
	}))
	t.Cleanup(server.Close)
	return server
}

func start(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Start(); err != nil {
		t.Fatal("could not start test process")
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
}
func bind(t *testing.T) string {
	listener, err := net.Listen("tcp4", "localhost:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return "localhost:" + strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}

func TestReleaseBinaries(t *testing.T) {
	server, agent := os.Getenv("ORBIT_TEST_SERVER"), os.Getenv("ORBIT_TEST_AGENT")
	if server == "" && agent == "" {
		t.Skip("set ORBIT_TEST_SERVER and ORBIT_TEST_AGENT to run the binary test")
	}
	if server == "" || agent == "" {
		t.Fatal("both binary paths are required")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	home := t.TempDir()
	ui, enroll := bind(t), bind(t)
	for ui == enroll {
		enroll = bind(t)
	}
	cmd := exec.CommandContext(ctx, server)
	cmd.Dir = ".."
	cmd.Env = []string{"ORBIT_DATA=" + home, "ORBIT_LISTEN=" + ui, "ORBIT_COLLECTOR_LISTEN=" + enroll}
	start(t, cmd)
	roots := x509.NewCertPool()
	jar, _ := cookiejar.New(nil)
	client := http.Client{Timeout: 20 * time.Second, Jar: jar, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	base := "https://" + ui
	for attempt := 0; ; attempt++ {
		if attempt >= 150 {
			t.Fatal("dashboard did not start")
		}
		if pem, err := os.ReadFile(filepath.Join(home, "https.pem")); err == nil && roots.AppendCertsFromPEM(pem) {
			if res, err := client.Get(base + "/healthz"); err == nil {
				res.Body.Close()
				if res.StatusCode == 204 {
					break
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	key, err := os.ReadFile(filepath.Join(home, "dashboard.key"))
	if err != nil {
		t.Fatal("missing test key")
	}
	res, err := client.PostForm(base+"/login", url.Values{"key": {string(key)}})
	if err != nil || res.StatusCode != 303 {
		t.Fatal("sign-in failed")
	}
	res.Body.Close()
	api := func(path string, data object) object {
		t.Helper()
		var r *http.Response
		var err error
		if data == nil {
			r, err = client.Get(base + path)
		} else {
			body, _ := json.Marshal(data)
			r, err = client.Post(base+path, "application/json", bytes.NewReader(body))
		}
		if err != nil {
			t.Fatal("dashboard request failed", path)
		}
		defer r.Body.Close()
		var reply object
		if r.StatusCode != 200 || json.NewDecoder(r.Body).Decode(&reply) != nil {
			t.Fatal("dashboard response", path, r.StatusCode)
		}
		return reply
	}
	private := rand.Text()
	peersPerNode := 1
	compare := os.Getenv("ORBIT_TEST_BANDWIDTH") == "1"
	if compare {
		peersPerNode = 128
	}
	feed, err := client.Get(base + "/api/live")
	if err != nil || feed.StatusCode != 200 {
		t.Fatal("live subscription unavailable")
	}
	defer feed.Body.Close()
	scanner := bufio.NewScanner(feed.Body)
	scanner.Buffer(make([]byte, 8192), 2<<20)
	for _, coin := range []string{"BTC", "XMR", "XRP"} {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0700); err != nil {
			t.Fatal(err)
		}
		fixture := rpcFixture(t, private, peersPerNode)
		file := filepath.Join(dir, "config.json")
		data, _ := json.Marshal(object{"dashboard": "https://" + enroll, "node": object{"coin": coin, "url": fixture.URL}})
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		invoke := func(op string, extras ...string) *exec.Cmd {
			args := append([]string{op, "-config", file, "-state", dir}, extras...)
			return exec.CommandContext(ctx, agent, args...)
		}
		if err := invoke("check").Run(); err != nil {
			t.Fatal("local reading failed", coin)
		}
		invite := api("/api/invite", object{"coin": coin, "name": "Fixture " + coin})
		join := invoke("pair", "-fingerprint", invite["fingerprint"].(string))
		join.Stdin = strings.NewReader(invite["code"].(string) + "\n")
		if err := join.Run(); err != nil {
			t.Fatal("enrollment failed", coin)
		}
		start(t, invoke("run"))
	}
	type reading struct {
		ID, Coin, State   string
		Connected, Online bool
		Effective         int `json:"effective_ms"`
		Snapshot          struct {
			Chain struct{ Height int }
			Peers struct {
				Items []struct {
					RX        string `json:"rx_bytes"`
					Direction string
					IP        *string
				}
			}
		}
	}
	ids := map[string]string{}
	first := map[string]string{}
	moved := map[string]bool{}
	override := false
	for scanner.Scan() {
		line, ok := strings.CutPrefix(scanner.Text(), "data: ")
		if !ok {
			continue
		}
		if strings.Contains(line, private) {
			t.Fatal("raw peer identifier in browser feed")
		}
		var out struct{ Nodes []reading }
		if json.Unmarshal([]byte(line), &out) != nil {
			t.Fatal("invalid feed")
		}
		for _, n := range out.Nodes {
			if !n.Connected || !n.Online {
				continue
			}
			peers := n.Snapshot.Peers.Items
			if n.Snapshot.Chain.Height != 71 || len(peers) != peersPerNode || peers[0].RX == "" || peers[0].Direction != "inbound" || peers[0].IP != nil {
				t.Fatal("unexpected node reading", n.Coin)
			}
			if ids[n.Coin] == "" {
				ids[n.Coin], first[n.Coin] = n.ID, peers[0].RX
				if n.Coin == "BTC" {
					api("/api/node", object{"action": "poll", "id": n.ID, "poll_ms": 500})
				}
			}
			if first[n.Coin] != peers[0].RX {
				moved[n.Coin] = true
			}
			if n.Coin == "BTC" && n.Effective == 500 {
				override = true
			}
		}
		if len(moved) == 3 && override {
			break
		}
	}
	if len(moved) != 3 || !override {
		t.Fatalf("missing counter updates or polling acknowledgment (%d connected, %d changed)", len(ids), len(moved))
	}
	if compare {
		measureFeeds(t, &client, base, private, feed)
	}
	for _, id := range ids {
		api("/api/node", object{"id": id, "action": "revoke"})
	}
	revoked := api("/api/nodes", nil)["nodes"].([]any)
	if len(revoked) != 3 {
		t.Fatal("unexpected registrations")
	}
	for _, raw := range revoked {
		n := raw.(object)
		if n["state"] != "revoked" || n["connected"] != false || n["online"] != false {
			t.Fatal("revocation did not stop active stream")
		}
	}
}
