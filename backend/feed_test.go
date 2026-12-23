package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// All comparisons run after the same sanitization used by the browser feed.
func TestCompactPeerMeasurements(t *testing.T) {
	g := &locator{}
	prior := g.clean(fixture(t))
	now := time.Now().UTC()
	update := compactPeers(prior, prior, "sample", 250, now)
	if update == nil || len(update.Counters) != 0 {
		t.Fatal("quiet sample should not include counters")
	}
	const precise = "9007199254740995"
	next := g.clean(fixture(t))
	peer := object(array(object(next["peers"])["items"])[1])
	peer["rx_bytes"] = precise
	peer["tx_bytes"] = nil
	peer["age_s"] = float64(123)
	peer["latency_ms"] = 0.25
	update = compactPeers(prior, next, "sample", 500, now)
	if update == nil || update.Effective != 500 || update.LastSeen != now || len(update.Counters) != 1 || update.Counters[0] != [5]any{1, precise, nil, float64(123), 0.25} {
		t.Fatal("wrong counter index, precision or unavailable metric")
	}
	for _, field := range []string{"id", "direction", "network", "location"} {
		saved := peer[field]
		peer[field] = "changed"
		if compactPeers(prior, next, "sample", 250, now) != nil {
			t.Fatal("reused a peer baseline after changing", field)
		}
		peer[field] = saved
	}
	peers := object(next["peers"])
	peers["detail"] = "partial"
	if compactPeers(prior, next, "sample", 250, now) != nil {
		t.Fatal("partial peer list should replace row")
	}
	peers["detail"] = "complete"
	peers["items"] = array(peers["items"])[:1]
	if compactPeers(prior, next, "sample", 250, now) != nil {
		t.Fatal("peer closure should replace row")
	}
}

func TestCompactViewersAndSlowReader(t *testing.T) {
	h := &hub{nodes: map[string]*node{}, changed: make(chan struct{})}
	var fast, slow feedCursor
	base := fast.next(h)
	if base.Nodes == nil || len(*base.Nodes) != 0 {
		t.Fatal("empty dashboard missed initial seed")
	}
	report := fixture(t)
	for i := range 256 {
		reg := fakeRegistration()
		reg.Name = fmt.Sprintf("Test %d", i)
		h.nodes[reg.ID] = &node{registration: reg, online: true, report: report}
	}
	seed := fast.next(h)
	slow.next(h)
	if seed.Nodes == nil || len(*seed.Nodes) != 256 {
		t.Fatal("expected 256 collectors in seed")
	}
	n := h.nodes[(*seed.Nodes)[30].ID]
	for i := range 2 {
		h.publish(n, &peerUpdate{ID: n.ID, Sampled: "test"})
		e := fast.next(h)
		if e.Seq != uint64(i+1) || e.Nodes != nil || len(e.Replace) != 0 || len(e.Reset) != 0 || len(e.Updates) != 1 || e.Updates[0].ID != n.ID {
			t.Fatal("expected just one collector change")
		}
	}
	missed := slow.next(h)
	if len(missed.Updates) != 0 || len(missed.Replace) != 1 || missed.Replace[0].ID != n.ID || !slices.Equal(missed.Reset, []string{n.ID}) {
		t.Fatal("slow viewer did not receive a quiet replacement")
	}
	if raw, err := json.Marshal(fast.next(h)); err != nil || string(raw) != `{"seq":3}` {
		t.Fatal("heartbeat duplicated reports")
	}
	n.State = "revoked"
	h.publish(n, nil)
	if e := fast.next(h); e.Nodes == nil || len(*e.Nodes) != 255 {
		t.Fatal("roster did not refresh on revocation")
	}
	if fast.next(h).Seq != 1 {
		t.Fatal("reseed should restart sequencing")
	}
}

func TestCompactHTTPS(t *testing.T) {
	server, key, d := testDashboard(t, t.TempDir())
	endpoint := server.URL + "/api/live"
	compact := endpoint + "?compact=1"
	request(t, viewer(t, server, ""), "GET", compact, "", 401)
	user := viewer(t, server, key)
	n := addTestNode(t, d)
	addTestNode(t, d)
	h := d.hub
	n.online = true
	n.report = h.geo.clean(fixture(t))
	old := n.report
	id, keyHash := n.ID, n.KeyHash
	subscribe := func(url string) func() feedEvent {
		rsp, err := user.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { rsp.Body.Close() })
		if rsp.StatusCode != 200 || rsp.Header.Get("Content-Type") != "text/event-stream" {
			t.Fatal("missing authenticated stream")
		}
		scanner := bufio.NewScanner(rsp.Body)
		return func() feedEvent {
			t.Helper()
			for scanner.Scan() {
				body, ok := bytes.CutPrefix(scanner.Bytes(), []byte("data: "))
				if !ok {
					continue
				}
				var event feedEvent
				if bytes.Contains(body, []byte(keyHash)) || json.Unmarshal(body, &event) != nil {
					t.Fatal("bad live payload or key fingerprint exposed")
				}
				return event
			}
			t.Fatalf("stream ended early: %v", scanner.Err())
			return feedEvent{}
		}
	}
	read, legacy := subscribe(compact), subscribe(endpoint)
	for _, next := range []func() feedEvent{read, legacy} {
		if e := next(); e.Nodes == nil || len(*e.Nodes) != 2 {
			t.Fatal("both feeds should start with the whole roster")
		}
	}
	next := h.geo.clean(fixture(t))
	peer := object(array(object(next["peers"])["items"])[0])
	peer["rx_bytes"] = "123456789123456789"
	h.mu.Lock()
	n.report = next
	h.publish(n, compactPeers(old, next, id, 250, time.Now().UTC()))
	h.mu.Unlock()
	if e := read(); len(e.Updates) != 1 || len(e.Updates[0].Counters) != 1 || e.Updates[0].Counters[0][1] != peer["rx_bytes"] || e.Nodes != nil {
		t.Fatal("compact event missed counter change")
	}
	if e := legacy(); e.Nodes == nil || len(*e.Nodes) != 2 {
		t.Fatal("legacy stream lost full state")
	}
	if e := subscribe(compact)(); e.Nodes == nil || len(*e.Nodes) != 2 {
		t.Fatal("resubscription failed to seed")
	}
	for _, action := range []string{"pause", "resume", "revoke"} {
		request(t, user, http.MethodPost, server.URL+"/api/node", fmt.Sprintf(`{"id":%q,"action":%q}`, id, action), 200)
		e := read()
		if action == "revoke" {
			data, _ := json.Marshal(e)
			if e.Nodes == nil || len(*e.Nodes) != 1 || strings.Contains(string(data), id) {
				t.Fatal("revoked collector retained")
			}
		} else if len(e.Replace) != 1 || e.Replace[0].ID != id || e.Replace[0].Online || e.Replace[0].Report != nil {
			t.Fatal("stale live state after", action)
		}
	}
}
