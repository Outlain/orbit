package main

import (
	"reflect"
	"time"
)

// A compact browser event is computed once per agent sample, exclusively
// from the sanitized view. The wire keeps byte counters as decimal strings.
type peerUpdate struct {
	ID        string    `json:"id"`
	LastSeen  time.Time `json:"last_seen"`
	Effective int       `json:"effective_ms"`
	Sampled   string    `json:"sampled_at"`
	Counters  [][5]any  `json:"counters,omitempty"`
}

// Only agent deltas preserve every non-peer field except sampled_at. If the
// peer list changes shape or identity, send a replacement row instead.
func compactPeers(previous, safe M, id string, ms int, now time.Time) *peerUpdate {
	before, after := object(previous["peers"]), object(safe["peers"])
	if before["detail"] != "complete" || after["detail"] != "complete" {
		return nil
	}
	old, items := array(before["items"]), array(after["items"])
	if len(old) != len(items) {
		return nil
	}
	p := &peerUpdate{ID: id, LastSeen: now, Effective: ms, Sampled: textOf(safe["sampled_at"])}
	for i, item := range items {
		a, b := object(old[i]), object(item)
		if a["id"] != b["id"] || a["network"] != b["network"] || a["direction"] != b["direction"] || !reflect.DeepEqual(a["location"], b["location"]) {
			return nil
		}
		if a["rx_bytes"] != b["rx_bytes"] || a["tx_bytes"] != b["tx_bytes"] || a["age_s"] != b["age_s"] || a["latency_ms"] != b["latency_ms"] {
			p.Counters = append(p.Counters, [5]any{i, b["rx_bytes"], b["tx_bytes"], b["age_s"], b["latency_ms"]})
		}
	}
	return p
}

// Mutations other than a confirmed peer-only delta invalidate cached changes.
func (h *hub) publish(n *node, update *peerUpdate) {
	n.revision++
	n.update = update
	h.notify()
}

// Per viewer we retain one revision number per node, never a queue of
// snapshots. A slow viewer receives the latest row with a quiet baseline.
type feedCursor struct {
	seq  uint64
	seen map[string]uint64
}

type feedEvent struct {
	Nodes   *[]view       `json:"nodes,omitempty"`
	Seq     uint64        `json:"seq,omitempty"`
	Replace []view        `json:"replace,omitempty"`
	Updates []*peerUpdate `json:"updates,omitempty"`
	Reset   []string      `json:"reset,omitempty"`
}

// Called with h.mu held. Only immutable data leaves the lock. The initial
// roster (including an empty one) and membership changes start a new sequence.
func (c *feedCursor) next(h *hub) feedEvent {
	var event feedEvent
	count := 0
	seed := c.seen == nil
	for id, n := range h.nodes {
		if n.State == "revoked" {
			continue
		}
		count++
		rev, ok := c.seen[id]
		if !ok {
			seed = true
			continue
		}
		if rev == n.revision {
			continue
		}
		if rev+1 != n.revision {
			event.Reset = append(event.Reset, id)
		}
		if rev+1 == n.revision && n.update != nil {
			event.Updates = append(event.Updates, n.update)
		} else {
			event.Replace = append(event.Replace, n.view(true))
		}
		c.seen[id] = n.revision
	}
	if seed || count != len(c.seen) {
		list := h.views(true)
		c.seen = make(map[string]uint64, count)
		for _, v := range list {
			c.seen[v.ID] = h.nodes[v.ID].revision
		}
		c.seq = 0
		return feedEvent{Nodes: &list, Reset: event.Reset}
	}
	c.seq++
	event.Seq = c.seq
	return event
}
