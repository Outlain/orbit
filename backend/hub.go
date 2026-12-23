package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type M = map[string]any
type registration struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Coin    string    `json:"coin"`
	Poll    int       `json:"poll_ms"`
	State   string    `json:"state"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires"`
	KeyHash string    `json:"key_hash,omitempty"`
}
type node struct {
	registration
	conn      *connection
	last      time.Time
	online    bool
	effective int
	report    M // immutable sanitized report, replaced on each sample
	history   accumulator
	revision  uint64
	update    *peerUpdate
}
type connection struct {
	cancel context.CancelFunc
	poll   chan struct{}
}
type hub struct {
	mu           sync.Mutex
	db           *sql.DB
	ca           *authority
	geo          *locator
	live         *store
	nodes        map[string]*node
	invites      map[string]invitation
	rateReset    time.Time
	attempts     int
	changed      chan struct{}
	viewers      int
	archive      chan struct{}
	storageError bool
}

func readJSON(w http.ResponseWriter, r *http.Request, target any, max int64) bool {
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if typ != "application/json" {
		http.Error(w, "JSON required", 415)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, max))
	dec.DisallowUnknownFields()
	if dec.Decode(target) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "bad request", 400)
		return false
	}
	return true
}
func sendJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func openHub(db *sql.DB, frontend fs.FS, geoPath string) (*hub, error) {
	h := &hub{db: db, nodes: map[string]*node{}, invites: map[string]invitation{}, changed: make(chan struct{}), archive: make(chan struct{}, 1)}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS live_settings(id INTEGER PRIMARY KEY CHECK(id=1), revision INTEGER NOT NULL, settings TEXT NOT NULL);
 INSERT OR IGNORE INTO live_settings VALUES (1,0,'{}');
 CREATE TABLE IF NOT EXISTS issuer(id INTEGER PRIMARY KEY CHECK(id=1), identity BLOB NOT NULL);
 CREATE TABLE IF NOT EXISTS collectors(id TEXT PRIMARY KEY, registration TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS minutes(id TEXT NOT NULL, minute INTEGER NOT NULL, sample TEXT NOT NULL, PRIMARY KEY(id,minute));
 CREATE INDEX IF NOT EXISTS expire_minutes ON minutes(minute);`)
	if err != nil {
		return nil, err
	}
	h.live = &store{db: db, live: true, changed: make(chan struct{})}
	var saved []byte
	if err = db.QueryRow("SELECT revision,settings FROM live_settings WHERE id=1").Scan(&h.live.state.Revision, &saved); err != nil {
		return nil, err
	}
	if h.live.state.Settings, err = mergeSettings(nil, saved, true); err != nil {
		return nil, err
	}
	var raw []byte
	err = db.QueryRow("SELECT identity FROM issuer WHERE id=1").Scan(&raw)
	missing := errors.Is(err, sql.ErrNoRows)
	if err != nil && !missing {
		return nil, err
	}
	if h.ca, err = newAuthority(raw); err != nil {
		return nil, err
	}
	if missing {
		if _, err = db.Exec("INSERT INTO issuer VALUES(1,?)", h.ca.encode()); err != nil {
			return nil, err
		}
	}
	rows, err := db.Query("SELECT registration FROM collectors")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var reg registration
		if rows.Scan(&saved) != nil || json.Unmarshal(saved, &reg) != nil || !reg.valid() {
			return nil, invalidIdentity
		}
		h.nodes[reg.ID] = &node{registration: reg}
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	if h.geo, err = openLocator(frontend, geoPath); err != nil {
		return nil, err
	}
	return h, nil
}

var idPattern = regexp.MustCompile("^[a-f0-9]{24}$")
var namePattern = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9 _.-]{0,47}$")
var keyPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func validPoll(n int) bool {
	return n == 0 || n == 100 || n == 250 || n == 500 || n == 1000 || n == 2000
}
func validCoin(c string) bool { return c == "BTC" || c == "XMR" || c == "XRP" }
func (reg registration) valid() bool {
	return idPattern.MatchString(reg.ID) && namePattern.MatchString(reg.Name) && validCoin(reg.Coin) && validPoll(reg.Poll) && keyPattern.MatchString(reg.KeyHash) && (reg.State == "active" || reg.State == "paused" || reg.State == "revoked")
}
func (h *hub) notify() { close(h.changed); h.changed = make(chan struct{}) }
func (h *hub) saveRegistration(reg registration) error {
	if !reg.valid() {
		return invalidIdentity
	}
	raw, _ := json.Marshal(reg)
	if _, err := h.db.Exec("INSERT OR REPLACE INTO collectors VALUES(?,?)", reg.ID, string(raw)); err != nil {
		return err
	}
	n := h.nodes[reg.ID]
	if n == nil {
		n = &node{}
		h.nodes[reg.ID] = n
	}
	n.registration = reg
	if reg.State != "active" {
		if n.conn != nil {
			n.conn.cancel()
		}
		n.conn = nil
		n.online = false
		n.report = nil
		n.history = accumulator{}
	}
	h.publish(n, nil)
	h.signalPoll()
	return nil
}
func (h *hub) signalPoll() {
	for _, n := range h.nodes {
		if n.conn != nil {
			select {
			case n.conn.poll <- struct{}{}:
			default:
			}
		}
	}
}
func (h *hub) hasNodes() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, n := range h.nodes {
		if n.State != "revoked" {
			return true
		}
	}
	return false
}

type view struct {
	registration
	Connected bool       `json:"connected"`
	Online    bool       `json:"online"`
	LastSeen  *time.Time `json:"last_seen"`
	Effective int        `json:"effective_ms"`
	Report    M          `json:"snapshot"`
}

func (n *node) view(withReports bool) view {
	v := view{registration: n.registration, Connected: n.conn != nil, Online: n.online, Effective: n.effective}
	v.KeyHash = ""
	if !n.last.IsZero() {
		last := n.last
		v.LastSeen = &last
	}
	if withReports {
		v.Report = n.report
	}
	return v
}

func (h *hub) views(withReports bool) []view {
	list := make([]view, 0, len(h.nodes))
	for _, n := range h.nodes {
		if withReports && n.State == "revoked" {
			continue
		}
		list = append(list, n.view(withReports))
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Created.Equal(list[j].Created) {
			return list[i].ID < list[j].ID
		}
		return list[i].Created.Before(list[j].Created)
	})
	return list
}
func (d *dashboard) admin(w http.ResponseWriter, r *http.Request) {
	h := d.hub
	switch r.URL.Path {
	case "/api/nodes":
		h.mu.Lock()
		reply := M{"nodes": h.views(false), "fingerprint": digest(h.ca.root.Raw), "geo": h.geo.reader != nil, "storage_error": h.storageError}
		h.mu.Unlock()
		sendJSON(w, reply)
	case "/api/invite":
		var body struct{ Name, Coin string }
		if !readJSON(w, r, &body, 512) {
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		name := strings.TrimSpace(body.Name)
		if !namePattern.MatchString(name) || !validCoin(body.Coin) {
			http.Error(w, "invalid name or coin", 400)
			return
		}
		now := time.Now()
		for k, inv := range h.invites {
			if !now.Before(inv.Expires) {
				delete(h.invites, k)
			}
		}
		if len(h.invites) >= 32 || len(h.nodes) >= 256 {
			http.Error(w, "enrollment limit reached", 429)
			return
		}
		code := randomHex()
		expires := now.Add(10 * time.Minute)
		h.invites[digest([]byte(code))] = invitation{name, body.Coin, expires}
		sendJSON(w, M{"code": code, "expires": expires.UTC(), "fingerprint": digest(h.ca.root.Raw)})
	case "/api/node":
		var body struct {
			ID, Action string
			Poll       *int `json:"poll_ms"`
		}
		if !readJSON(w, r, &body, 512) {
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		n := h.nodes[body.ID]
		if n == nil || n.State == "revoked" {
			http.Error(w, "unavailable", 404)
			return
		}
		reg := n.registration
		switch body.Action {
		case "poll":
			if body.Poll == nil || !validPoll(*body.Poll) {
				http.Error(w, "unsupported interval", 400)
				return
			}
			reg.Poll = *body.Poll
		case "revoke":
			reg.State = "revoked"
		case "resume":
			reg.State = "active"
		case "pause":
			reg.State = "paused"
		default:
			http.Error(w, "unknown action", 400)
			return
		}
		if h.saveRegistration(reg) != nil {
			http.Error(w, "could not update node", 500)
			return
		}
		sendJSON(w, M{"saved": true})
	}
}
func (d *dashboard) liveFeed(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	if r.Method == http.MethodHead {
		return
	}
	h := d.hub
	h.mu.Lock()
	h.viewers++
	h.signalPoll()
	h.mu.Unlock()
	defer func() { h.mu.Lock(); h.viewers--; h.signalPoll(); h.mu.Unlock() }()
	ctl := http.NewResponseController(w)
	defer ctl.SetWriteDeadline(time.Time{})
	compact := r.URL.Query().Get("compact") == "1"
	var cursor feedCursor
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		sent := time.Now()
		ctl.SetWriteDeadline(sent.Add(10 * time.Second))
		if !d.signedIn(r) {
			io.WriteString(w, "event: expired\ndata: {}\n\n")
			return
		}
		h.mu.Lock()
		changed := h.changed
		var event any
		if compact {
			event = cursor.next(h)
		} else {
			event = M{"nodes": h.views(true)}
		}
		h.mu.Unlock()
		data, err := json.Marshal(event)
		if err != nil {
			return
		}
		if _, err = w.Write(append(append([]byte("data: "), data...), '\n', '\n')); err != nil || ctl.Flush() != nil {
			return
		}
		ctl.SetWriteDeadline(time.Time{})
		select {
		case <-r.Context().Done():
			return
		case <-changed:
			// A busy fleet can wake the viewer hundreds of times per second.
			// Batch adjacent changes to at most 30 data updates per second.
			if delay := time.Second/30 - time.Since(sent); compact && delay > 0 {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(delay):
				}
			}
		case <-ticker.C:
		}
	}
}
