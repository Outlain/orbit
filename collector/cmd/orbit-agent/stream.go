package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"reflect"
	"strings"
	"time"

	"github.com/coder/websocket"
)

type sampleReader interface {
	Sample(context.Context, string, string) (map[string]any, error)
}
type object = map[string]any

func sessionID() string {
	var id [12]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func interval(data []byte) int {
	// The only permitted dashboard instruction is a polling interval.
	var control struct {
		Type string `json:"type"`
		MS   int    `json:"ms"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&control) != nil || control.Type != "poll" || d.Decode(new(any)) != io.EOF {
		return 0
	}
	switch control.MS {
	case 100, 250, 500, 1000, 2000, 5000:
		return control.MS
	}
	return 0
}

type reports struct {
	lastFull time.Time
	last     object
	peers    map[string]object
	seq      uint64
}

func (r *reports) frame(s object, ms int, now time.Time) object {
	r.seq++
	f := object{"seq": r.seq, "ms": ms}
	if s == nil {
		r.last = nil
		r.peers = nil
		f["type"] = "offline"
		return f
	}
	p, _ := s["peers"].(object)
	items, _ := p["items"].([]any)
	current := make(map[string]object, len(items))
	changed := make([]object, 0)
	closed := make([]string, 0)
	for _, raw := range items {
		v := raw.(object)
		id := v["id"].(string)
		previous := r.peers[id]
		current[id] = v
		// Age and ping are refreshed with metadata. They must not force a full
		// peer report on every tick while the connection itself is idle.
		if previous == nil || v["rx_bytes"] != previous["rx_bytes"] || v["tx_bytes"] != previous["tx_bytes"] || v["ip"] != previous["ip"] || v["network"] != previous["network"] || v["direction"] != previous["direction"] {
			changed = append(changed, v)
		}
	}
	for id := range r.peers {
		if current[id] == nil {
			closed = append(closed, id)
		}
	}
	partial := p["detail"] != "complete"
	full := r.last == nil || now.Sub(r.lastFull) >= 15*time.Second || partial || r.last["peers"].(object)["detail"] != "complete"
	if !full {
		for _, key := range []string{"session_id", "network", "app", "origin", "traffic", "chain", "recent", "metrics", "mining", "issues"} {
			if !reflect.DeepEqual(s[key], r.last[key]) {
				full = true
				break
			}
		}
	}
	if full {
		f["type"], f["snapshot"] = "snapshot", s
		r.lastFull = now
	} else {
		f["type"], f["sampled_at"], f["changed"], f["closed"] = "delta", s["sampled_at"], changed, closed
	}
	r.peers = current
	r.last = s
	return f
}

func readPolls(ctx context.Context, s *websocket.Conn, commands chan<- int) {
	defer close(commands)
	for {
		typ, data, err := s.Read(ctx)
		if err != nil || typ != websocket.MessageText {
			return
		}
		ms := interval(data)
		if ms == 0 {
			return
		}
		select {
		case commands <- ms:
		case <-ctx.Done():
			return
		}
	}
}

func sendFrame(ctx context.Context, s *websocket.Conn, frame object) error {
	body, err := json.Marshal(frame)
	if err != nil || len(body) > 2<<20 {
		return errors.New("invalid or oversized report")
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	return s.Write(ctx, websocket.MessageText, body)
}

// Pace by the preceding request's elapsed time, including slow writes.
// Bound idle or offline polling to five seconds and never overlap calls.
func nextInterval(requested, penalty int, elapsed time.Duration, offline bool) int {
	if offline {
		return 5000
	}
	if elapsed >= time.Duration(requested)*time.Millisecond {
		return min(5000, max(requested, int(elapsed.Milliseconds())*2))
	}
	return max(requested, penalty/2)
}

var errRenew = errors.New("renew certificate")
var errDisconnected = errors.New("collector stream interrupted")

func stream(parent context.Context, c config, id identity, conf *tls.Config, reader sampleReader, origin *origins, renewAt time.Time) error {
	client := transport(conf)
	defer client.CloseIdleConnections()
	ctx, stop := context.WithCancel(parent)
	defer stop()
	dial, cancel := context.WithTimeout(ctx, 10*time.Second)
	s, _, err := websocket.Dial(dial, "wss"+strings.TrimPrefix(c.Dashboard, "https")+"/stream", &websocket.DialOptions{HTTPClient: client})
	cancel()
	if err != nil {
		return errDisconnected
	}
	defer s.CloseNow()
	s.SetReadLimit(512)
	commands := make(chan int, 1)
	go readPolls(ctx, s, commands)

	// A single subscription lets changes to the requested sampling interval
	// apply without reconnecting or starting additional sampling workers.
	var requested int
	select {
	case requested = <-commands:
		if requested == 0 {
			return errDisconnected
		}
	case <-time.After(10 * time.Second):
		return errDisconnected
	case <-ctx.Done():
		return ctx.Err()
	}
	log.Print("Authenticated collector connected")
	next := time.NewTimer(0)
	defer next.Stop()
	renewTimer := time.NewTimer(time.Until(renewAt))
	defer renewTimer.Stop()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	var report reports
	var previous time.Time
	effective := requested
	session := sessionID()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-renewTimer.C:
			return errRenew
		case <-ping.C:
			pingCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			err := s.Ping(pingCtx)
			cancel()
			if err != nil {
				return errDisconnected
			}
		case ms, ok := <-commands:
			if !ok {
				return errDisconnected
			}
			if requested != ms {
				requested = ms
				effective = ms
				next.Reset(time.Until(previous.Add(time.Duration(ms) * time.Millisecond)))
			}
		case <-next.C:
			previous = time.Now()
			sampleCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			value, err := reader.Sample(sampleCtx, id.ID, session)
			cancel()
			if err != nil || value == nil {
				value = nil
				if report.seq == 0 || report.last != nil {
					log.Print("Local node readings unavailable. Retrying.")
				}
				session = sessionID()
			} else {
				if report.last == nil {
					log.Print("Local node responding")
				}
				value["origin"] = origin.current()
			}
			elapsed := time.Since(previous)
			effective = nextInterval(requested, effective, elapsed, value == nil)
			if err := sendFrame(ctx, s, report.frame(value, effective, time.Now())); err != nil {
				return errDisconnected
			}
			next.Reset(time.Until(previous.Add(time.Duration(effective) * time.Millisecond)))
		}
	}
}

func runAgent(ctx context.Context, c config, dir string, reader sampleReader) error {
	origin := startOrigins(ctx, c)
	backoff := time.Second
	var retryRenewal time.Time
	for ctx.Err() == nil {
		id, err := loadIdentity(dir)
		if err != nil || id.Coin != c.Node.Coin {
			return invalidIdentity
		}
		conf, err := id.tlsConfig()
		if err != nil {
			return err
		}
		renewAt := conf.Certificates[0].Leaf.NotAfter.Add(-renewalWindow)
		if renewAt.Before(retryRenewal) {
			renewAt = retryRenewal
		}
		if time.Now().After(renewAt) {
			if renew(ctx, c.Dashboard, dir, id, conf) == nil {
				log.Print("Collector identity renewed")
				retryRenewal = time.Time{}
				continue
			}
			log.Print("Renewal failed. Retrying in one hour while the current certificate is valid.")
			retryRenewal = time.Now().Add(time.Hour)
			renewAt = retryRenewal
		}
		began := time.Now()
		err = stream(ctx, c, id, conf, reader, origin, renewAt)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, errRenew) {
			continue
		}
		if time.Since(began) > time.Minute {
			backoff = time.Second
		}
		log.Printf("Collector link unavailable. Retrying in %s.", backoff)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(backoff):
		}
		backoff = min(time.Minute, 2*backoff)
	}
	return nil
}
