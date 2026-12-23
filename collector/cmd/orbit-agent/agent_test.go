package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Outlain/orbit/collector/adapters"
)

func TestSetup(t *testing.T) {
	for _, test := range []struct {
		proc  string
		coin  string
		input string
	}{
		{"bitcoind", "BTC", "\n\n\n/run/node/.cookie\n"},
		{"unknown", "XMR", "2\n\n\n\nhttp://localhost:3333\n\n/srv/pool/stratum\n"},
		{"monerod", "XMR", "\n\n\nreader\n/run/node/password\n\n\n"},
		{"xrpld", "XRP", "3\n\n\n\n\n"},
		{"rippled", "XRP", "\n\n\n\n\n"},
	} {
		proc := t.TempDir()
		if err := os.Mkdir(filepath.Join(proc, "1"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, "1", "comm"), []byte(test.proc), 0600); err != nil {
			t.Fatal(err)
		}
		detected := detectedCoin(proc)
		if test.proc != "unknown" && detected != test.coin {
			t.Fatalf("missed %s", test.proc)
		}
		var out, prompt bytes.Buffer
		if err := configure(strings.NewReader(test.input), &out, &prompt, detected); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(proc, "config.json")
		if err := os.WriteFile(file, out.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		c, err := loadConfig(file)
		if err != nil || c.Node.Coin != test.coin {
			t.Fatal("wizard produced invalid config")
		}
		if err := os.Mkdir(filepath.Join(proc, "2"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proc, "2", "comm"), []byte("monerod"), 0600); err != nil {
			t.Fatal(err)
		}
		if test.coin != "XMR" && detectedCoin(proc) != "" {
			t.Fatal("ambiguous detection")
		}
	}
}
func TestLocalOnly(t *testing.T) {
	c := config{Dashboard: "https://orbit.home.arpa:8444", Node: adapters.Config{Coin: "BTC", URL: "http://localhost:8332"}}
	for _, u := range []string{"http://example.invalid", "https://example.invalid/foo", "https://example.invalid?extra=1", (&url.URL{Scheme: "https", Host: "localhost", User: url.User("example")}).String(), ""} {
		changed := c
		changed.Dashboard = u
		if changed.validate() == nil {
			t.Fatal("accepted invalid dashboard address")
		}
	}
	c.Node.URL = "https://example.invalid"
	if c.validate() == nil {
		t.Fatal("accepted nonlocal node")
	}
	c.Node.URL = "http://localhost"
	c.IPv4 = "http://example.invalid"
	if c.validate() == nil {
		t.Fatal("accepted plaintext lookup")
	}
	c.IPv4 = ""
	if startOrigins(t.Context(), c).current()["ipv4"].Status != "disabled" {
		t.Fatal("unexpected external check")
	}
	file := filepath.Join(t.TempDir(), "origin")
	if err := os.WriteFile(file, []byte(net.IPv6loopback.String()), 0600); err != nil {
		t.Fatal(err)
	}
	if resolve(t.Context(), file, false).Status != "failed" {
		t.Fatal("loopback leaked")
	}
	if err := os.WriteFile(file, []byte(net.IPv4(8, 8, 8, 8).String()), 0600); err != nil {
		t.Fatal(err)
	}
	if resolve(t.Context(), file, false).Status != "failed" || resolve(t.Context(), file, true).Status != "detected" {
		t.Fatal("wrong origin family")
	}
}
func TestControls(t *testing.T) {
	for _, raw := range []string{
		`{"type":"poll","ms":1}`, `{"type":"shell","ms":250}`, `{"type":"poll","ms":250,"run":"other"}`, `{"type":"poll","ms":250}{}`, `null`, `{}`,
	} {
		if interval([]byte(raw)) != 0 {
			t.Fatal("accepted invalid control")
		}
	}
	for _, n := range []int{100, 250, 500, 1000, 2000, 5000} {
		b, _ := json.Marshal(object{"type": "poll", "ms": n})
		if interval(b) != n {
			t.Fatal("rejected preset")
		}
	}
	if nextInterval(250, 250, time.Second, false) != 2000 || nextInterval(250, 2000, time.Millisecond, false) != 1000 || nextInterval(100, 100, 0, true) != 5000 {
		t.Fatal("adaptive polling")
	}
}
func TestFrames(t *testing.T) {
	now := time.Now()
	snapshot := func(id, counter string) object {
		p := object{"id": id, "rx_bytes": counter}
		return object{"peers": object{"detail": "complete", "items": []any{p}}}
	}
	var r reports
	initial := snapshot("peerA", "1")
	if r.frame(initial, 250, now)["type"] != "snapshot" {
		t.Fatal("missing initial baseline")
	}
	if f := r.frame(initial, 250, now); f["type"] != "delta" || len(f["changed"].([]object)) != 0 {
		t.Fatal("idle delta")
	}
	changed := snapshot("peerA", "3")
	if f := r.frame(changed, 250, now); len(f["changed"].([]object)) != 1 || len(f["closed"].([]string)) != 0 {
		t.Fatal("missed traffic")
	}
	next := snapshot("peerB", "0")
	if f := r.frame(next, 250, now); len(f["changed"].([]object)) != 1 || len(f["closed"].([]string)) != 1 {
		t.Fatal("missing close")
	}
	if r.frame(next, 250, now.Add(16*time.Second))["type"] != "snapshot" {
		t.Fatal("scheduled full update")
	}
	if r.frame(nil, 250, now)["type"] != "offline" {
		t.Fatal("lost node")
	}
	if f := r.frame(next, 250, now); f["type"] != "snapshot" || f["seq"] != uint64(7) {
		t.Fatal("recovery requires full snapshot")
	}
	partial := snapshot("peerC", "2")
	partial["peers"].(object)["detail"] = "partial"
	if r.frame(partial, 250, now)["type"] != "snapshot" {
		t.Fatal("partial report could incorrectly close peers")
	}
}

type fakeNode struct{}

func (fakeNode) Sample(ctx context.Context, id, session string) (object, error) {
	return object{"node_id": id, "session_id": session, "peers": object{"detail": "complete", "items": []any{}}, "sampled_at": time.Now().UTC().Format(time.RFC3339Nano)}, nil
}
