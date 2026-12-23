package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"time"

	"github.com/Outlain/orbit/shared"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

type frame struct {
	Type     string   `json:"type"`
	Seq      uint64   `json:"seq"`
	MS       int      `json:"ms"`
	Snapshot M        `json:"snapshot"`
	Sampled  string   `json:"sampled_at"`
	Changed  []M      `json:"changed"`
	Closed   []string `json:"closed"`
}

func object(x any) M      { m, _ := x.(M); return m }
func array(x any) []any   { v, _ := x.([]any); return v }
func textOf(x any) string { s, _ := x.(string); return s }

// Apply changes to the private connection baseline. The browser only sees
// a separate redacted copy. Reject ambiguous updates and ask for a new
// baseline by ending the stream on a sequence gap.
func (f frame) next(previous M, id, coin string) (M, error) {
	raw := f.Snapshot
	switch f.Type {
	case "offline":
		return nil, nil
	case "snapshot":
		if raw == nil {
			return nil, shared.ErrInvalid
		}
	case "delta":
		if previous == nil || raw != nil || len(f.Changed)+len(f.Closed) > 2048 {
			return nil, shared.ErrInvalid
		}
		raw = maps.Clone(previous)
		raw["sampled_at"] = f.Sampled
		peers := maps.Clone(object(raw["peers"]))
		raw["peers"] = peers
		if len(f.Changed)+len(f.Closed) > 0 {
			if peers["detail"] != "complete" {
				return nil, shared.ErrInvalid
			}
			ids := map[string]bool{}
			changes := map[string]M{}
			for _, p := range f.Changed {
				key := textOf(p["id"])
				if key == "" || ids[key] {
					return nil, shared.ErrInvalid
				}
				ids[key] = true
				changes[key] = p
			}
			for _, key := range f.Closed {
				if ids[key] {
					return nil, shared.ErrInvalid
				}
				ids[key] = true
				changes[key] = nil
			}
			items := []any{}
			for _, p := range array(peers["items"]) {
				key := textOf(object(p)["id"])
				if changed, found := changes[key]; found {
					if changed != nil {
						items = append(items, changed)
					}
					delete(changes, key)
				} else {
					items = append(items, p)
				}
			}
			for _, p := range changes {
				if p == nil {
					return nil, shared.ErrInvalid
				}
				items = append(items, p)
			}
			peers["items"] = items
			peers["total"] = float64(len(items))
		}
	default:
		return nil, shared.ErrInvalid
	}
	if raw["node_id"] != id || raw["coin"] != coin || shared.ValidateObject(raw) != nil {
		return nil, shared.ErrInvalid
	}
	return raw, nil
}
func (h *hub) stream(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	n := h.authenticated(r)
	h.mu.Unlock()
	if n == nil {
		http.Error(w, "collector certificate required", 403)
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(2 << 20)
	ctx, cancel := context.WithDeadline(r.Context(), r.TLS.PeerCertificates[0].NotAfter)
	defer cancel()
	c := &connection{cancel, make(chan struct{}, 1)}
	h.mu.Lock()
	if h.authenticated(r) != n {
		h.mu.Unlock()
		return
	}
	if n.conn != nil {
		n.conn.cancel()
	}
	id, coin := n.ID, n.Coin
	n.conn = c
	n.online = false
	n.effective = 0
	n.history.reset()
	h.publish(n, nil)
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if n.conn == c {
			n.conn = nil
			n.online = false
			n.history.reset()
			h.publish(n, nil)
		}
	}()
	go h.sendPoll(ctx, ws, n, c)
	var raw, previousSafe M
	var since time.Time
	// Allow short network bursts while bounding sustained work per collector.
	lastRead, budget := time.Now(), 20.0
	for seq := uint64(1); ; seq++ {
		readCtx, stop := context.WithTimeout(ctx, 22*time.Second)
		kind, data, err := ws.Read(readCtx)
		stop()
		if err != nil || kind != websocket.MessageText {
			return
		}
		arrival := time.Now()
		budget = min(20.0, budget+20*arrival.Sub(lastRead).Seconds()) - 1
		lastRead = arrival
		if budget < 0 {
			return
		}
		var f frame
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if dec.Decode(&f) != nil || dec.Decode(new(any)) != io.EOF || f.Seq != seq || f.MS < 100 || f.MS > 60000 {
			return
		}
		raw, err = f.next(raw, id, coin)
		if err != nil {
			return
		}
		now := time.Now().UTC()
		if f.Type == "snapshot" {
			since = now
		}
		if raw != nil && now.Sub(since) > 40*time.Second {
			return
		}
		online := raw != nil && object(raw["app"])["rpc_status"] != "unreachable"
		var safe M
		var update *peerUpdate
		if online {
			safe = h.geo.clean(raw)
			if f.Type == "delta" && previousSafe != nil {
				update = compactPeers(previousSafe, safe, id, f.MS, now)
			}
		}
		previousSafe = safe
		h.mu.Lock()
		if n.conn != c || ctx.Err() != nil {
			h.mu.Unlock()
			return
		}
		if !online && !n.online && n.effective == f.MS {
			h.mu.Unlock()
			continue
		}
		n.online = online
		n.effective = f.MS
		if online {
			n.last = now
			n.report = safe
			n.history.observe(safe, now)
		} else {
			n.history.reset()
		}
		h.publish(n, update)
		h.mu.Unlock()
	}
}
func (h *hub) sendPoll(ctx context.Context, ws *websocket.Conn, n *node, c *connection) {
	defer c.cancel()
	last := 0
	for {
		h.mu.Lock()
		ms := n.Poll
		if h.viewers == 0 {
			ms = 5000
		}
		h.mu.Unlock()
		if ms == 0 {
			s, _ := h.live.current()
			var p struct {
				Poll int `json:"pollMs"`
			}
			json.Unmarshal(s.Settings, &p)
			ms = p.Poll
			if ms == 0 {
				ms = 250
			}
		}
		if last != ms {
			timeout, stop := context.WithTimeout(ctx, 5*time.Second)
			err := wsjson.Write(timeout, ws, M{"type": "poll", "ms": ms})
			stop()
			if err != nil {
				return
			}
			last = ms
		}
		select {
		case <-ctx.Done():
			return
		case <-c.poll:
		}
	}
}
