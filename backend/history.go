package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

const retention = 30 * 24 * time.Hour

type totals struct {
	rx, tx uint64
	valid  bool
}

func readTotals(raw M) totals {
	rx, rxErr := strconv.ParseUint(textOf(raw["rx_bytes"]), 10, 64)
	tx, txErr := strconv.ParseUint(textOf(raw["tx_bytes"]), 10, 64)
	return totals{rx, tx, rxErr == nil && txErr == nil}
}

type minute struct {
	Time     int64    `json:"time"`
	RX       *uint64  `json:"rx"`
	TX       *uint64  `json:"tx"`
	Coverage float64  `json:"seconds"`
	Source   string   `json:"source"`
	Peers    *int64   `json:"peers"`
	IPv4     int      `json:"v4"`
	IPv6     int      `json:"v6"`
	Tor      int      `json:"tor"`
	I2P      int      `json:"i2p"`
	State    string   `json:"state"`
	Height   *int64   `json:"height"`
	Pool     *int64   `json:"pool"`
	Hashrate *float64 `json:"hashrate"`
}
type accumulator struct {
	session  string
	previous map[string]totals
	at       time.Time
	sample   minute
	fresh    bool
}

func (a *accumulator) reset() { a.session = ""; a.previous = nil; a.at = time.Time{} }
func quantity(x any) *int64 {
	if v, ok := x.(float64); ok && v >= 0 && v < 1<<63 {
		number := int64(v)
		return &number
	}
	return nil
}
func (a *accumulator) observe(s M, now time.Time) {
	session := textOf(s["session_id"])
	if session != a.session || now.Sub(a.at) > 22*time.Second {
		a.reset()
	}
	peers, chain, metrics := object(s["peers"]), object(s["chain"]), object(s["metrics"])
	p := &a.sample
	p.Peers = quantity(peers["total"])
	p.Height = quantity(chain["height"])
	p.State = textOf(chain["state"])
	p.Pool = quantity(metrics["mempool_txs"])
	if p.Pool == nil {
		p.Pool = quantity(metrics["pool_txs"])
	}
	p.Hashrate = nil
	if rate, ok := object(object(s["mining"])["xmrig"])["hashrate_60s"].(float64); ok {
		p.Hashrate = &rate
	}
	p.IPv4, p.IPv6, p.Tor, p.I2P = 0, 0, 0, 0
	current := map[string]totals{}
	total := readTotals(object(s["traffic"]))
	source := "observed peers"
	if total.valid {
		current[""] = total
		source = "node"
	}
	for _, v := range array(peers["items"]) {
		peer := object(v)
		switch peer["network"] {
		case "ipv4":
			p.IPv4++
		case "ipv6":
			p.IPv6++
		case "tor":
			p.Tor++
		case "i2p":
			p.I2P++
		}
		if !total.valid {
			current[textOf(peer["id"])] = readTotals(peer)
		}
	}
	measured := false
	for id, after := range current {
		before := a.previous[id]
		if !after.valid || !before.valid || after.rx < before.rx || after.tx < before.tx {
			continue
		}
		if p.RX == nil {
			p.RX = new(uint64)
			p.TX = new(uint64)
			p.Source = source
		}
		if p.Source != source {
			p.Source = "mixed"
		}
		*p.RX += after.rx - before.rx
		*p.TX += after.tx - before.tx
		measured = true
	}
	if measured {
		p.Coverage += now.Sub(a.at).Seconds()
	}
	a.session = session
	a.at = now
	a.previous = current
	a.fresh = true
}

// One transaction per UTC minute. Only typed aggregate metrics go to disk.
func (h *hub) flush(now time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	tx, err := h.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("DELETE FROM minutes WHERE minute < ?", now.Add(-retention).Unix()); err != nil {
		return err
	}
	for _, n := range h.nodes {
		a := &n.history
		if !a.fresh {
			continue
		}
		item := a.sample
		item.Time = now.Truncate(time.Minute).Add(-time.Minute).Unix()
		raw, err := json.Marshal(item)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT OR REPLACE INTO minutes VALUES (?,?,?)", n.ID, item.Time, string(raw)); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	for _, n := range h.nodes {
		n.history.sample = minute{}
		n.history.fresh = false
	}
	return nil
}
func (h *hub) maintain() {
	for {
		now := time.Now()
		time.Sleep(time.Until(now.Truncate(time.Minute).Add(time.Minute)))
		err := h.flush(time.Now().UTC())
		h.mu.Lock()
		h.storageError = err != nil
		h.mu.Unlock()
	}
}

func (d *dashboard) history(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	hours, _ := strconv.Atoi(r.URL.Query().Get("hours"))
	if !idPattern.MatchString(id) || (hours != 1 && hours != 24 && hours != 168 && hours != 720) {
		http.Error(w, "invalid history request", 400)
		return
	}
	rows, err := d.db.QueryContext(r.Context(), "SELECT sample FROM minutes WHERE id=? AND minute>=? ORDER BY minute", id, time.Now().Add(-time.Duration(hours)*time.Hour).Unix())
	if err != nil {
		http.Error(w, "history unavailable", 500)
		return
	}
	defer rows.Close()
	// Keep at most 720 time buckets for the browser. Bytes sum, gauges use
	// the last available sample and coverage is the observed duration.
	width := int64(max(1, (hours*60+719)/720) * 60)
	list := []minute{}
	for rows.Next() {
		var raw []byte
		var p minute
		if rows.Scan(&raw) != nil || json.Unmarshal(raw, &p) != nil {
			http.Error(w, "invalid history", 500)
			return
		}
		p.Time = p.Time / width * width
		if l := len(list); l != 0 && list[l-1].Time == p.Time {
			prev := list[l-1]
			p.Coverage += prev.Coverage
			if p.RX == nil {
				p.RX = prev.RX
				p.TX = prev.TX
				p.Source = prev.Source
			} else if prev.RX != nil {
				*p.RX += *prev.RX
				*p.TX += *prev.TX
				if p.Source != prev.Source {
					p.Source = "mixed"
				}
			}
			list[l-1] = p
		} else {
			list = append(list, p)
		}
	}
	if rows.Err() != nil {
		http.Error(w, "history unavailable", 500)
		return
	}
	rows.Close()
	sendJSON(w, M{"samples": list, "bucket_seconds": width})
}
