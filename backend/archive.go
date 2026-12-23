package main

import (
	"bytes"
	"compress/gzip"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"filippo.io/age"
)

const archiveLimit = 64 << 20
const unpackLimit = 256 << 20

var errArchive = errors.New("invalid or oversized backup")
var errOccupied = errors.New("restore requires a fresh dashboard volume")

type manifest struct {
	Format           string
	Created          time.Time
	Issuer           []byte
	Simulation, Live json.RawMessage
	Nodes            []registration
}
type savedMinute struct {
	ID     string
	Sample minute
}

func (d *dashboard) credentials(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.ParseMultipartForm(archiveLimit+8192) != nil {
		http.Error(w, "invalid form", 400)
		return "", false
	}
	password := r.PostFormValue("passphrase")
	if subtle.ConstantTimeCompare([]byte(d.key), []byte(r.PostFormValue("key"))) != 1 || len(password) < 16 || len(password) > 512 {
		http.Error(w, "check the dashboard key and passphrase length", 403)
		return "", false
	}
	return password, true
}
func (d *dashboard) archiveHandler(w http.ResponseWriter, r *http.Request, restore bool) {
	select {
	case d.hub.archive <- struct{}{}:
		defer func() { <-d.hub.archive }()
	default:
		http.Error(w, "another backup operation is running", 409)
		return
	}
	ctl := http.NewResponseController(w)
	deadline := time.Now().Add(3 * time.Minute)
	ctl.SetReadDeadline(deadline)
	ctl.SetWriteDeadline(deadline)
	defer ctl.SetReadDeadline(time.Time{})
	defer ctl.SetWriteDeadline(time.Time{})
	r.Body = http.MaxBytesReader(w, r.Body, archiveLimit+8192)
	pass, ok := d.credentials(w, r)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if !ok {
		return
	}
	if restore {
		file, _, err := r.FormFile("archive")
		if err != nil {
			http.Error(w, "choose a backup", 400)
			return
		}
		defer file.Close()
		err = d.importArchive(file, pass)
		if errors.Is(err, errOccupied) {
			http.Error(w, errOccupied.Error(), 409)
			return
		}
		if err != nil {
			http.Error(w, "cannot restore backup, verify file and passphrase", 400)
			return
		}
		sendJSON(w, M{"restored": true})
	} else {
		data, err := d.exportArchive(pass, r.PostFormValue("history") == "on")
		if err != nil {
			http.Error(w, "cannot create backup, try excluding history", 500)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="orbit-backup.age"`)
		w.Write(data)
	}
}
func (d *dashboard) backup(w http.ResponseWriter, r *http.Request)  { d.archiveHandler(w, r, false) }
func (d *dashboard) restore(w http.ResponseWriter, r *http.Request) { d.archiveHandler(w, r, true) }

// Take a logical SQLite snapshot. No SQL statements, host paths, real-time
// peer data, login material or browser certificates enter the archive.
func (d *dashboard) exportArchive(pass string, history bool) ([]byte, error) {
	recipient, err := age.NewScryptRecipient(pass)
	if err != nil {
		return nil, err
	}
	recipient.SetWorkFactor(17)
	var out bytes.Buffer
	writer, err := age.Encrypt(&out, recipient)
	if err != nil {
		return nil, err
	}
	gz := gzip.NewWriter(writer)
	tx, err := d.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	m := manifest{Format: "orbit-1", Created: time.Now().UTC()}
	var sim, live []byte
	err = tx.QueryRow("SELECT identity,(SELECT settings FROM simulation_settings),(SELECT settings FROM live_settings) FROM issuer WHERE id=1").Scan(&m.Issuer, &sim, &live)
	if err != nil {
		return nil, err
	}
	m.Simulation = sim
	m.Live = live
	rows, err := tx.Query("SELECT registration FROM collectors")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var reg registration
		if rows.Scan(&raw) != nil || json.Unmarshal(raw, &reg) != nil {
			return nil, errArchive
		}
		m.Nodes = append(m.Nodes, reg)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	size := 0
	appendRecord := func(v any) error {
		data, err := json.Marshal(v)
		if err != nil {
			return err
		}
		size += len(data) + 1
		if size > unpackLimit || out.Len() > archiveLimit {
			return errArchive
		}
		_, err = gz.Write(append(data, '\n'))
		return err
	}
	if err = appendRecord(m); err != nil {
		return nil, err
	}
	if history {
		rows, err := tx.Query("SELECT id,sample FROM minutes WHERE minute>=?", time.Now().Add(-retention).Unix())
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var item savedMinute
			var raw []byte
			if rows.Scan(&item.ID, &raw) != nil || json.Unmarshal(raw, &item.Sample) != nil {
				return nil, errArchive
			}
			if err = appendRecord(item); err != nil {
				return nil, err
			}
		}
		if rows.Err() != nil {
			return nil, rows.Err()
		}
	}
	if tx.Commit() != nil || gz.Close() != nil || writer.Close() != nil || out.Len() > archiveLimit {
		return nil, errArchive
	}
	return out.Bytes(), nil
}
func (d *dashboard) importArchive(src io.Reader, pass string) error {
	identity, err := age.NewScryptIdentity(pass)
	if err != nil {
		return err
	}
	identity.SetMaxWorkFactor(17)
	plain, err := age.Decrypt(src, identity)
	if err != nil {
		return err
	}
	// Read through the authenticated end marker before touching the database.
	data, err := io.ReadAll(io.LimitReader(plain, archiveLimit+1))
	if err != nil || len(data) > archiveLimit {
		return errArchive
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	defer gz.Close()
	limited := &io.LimitedReader{R: gz, N: unpackLimit + 1}
	dec := json.NewDecoder(limited)
	dec.DisallowUnknownFields()
	var m manifest
	if dec.Decode(&m) != nil || m.Format != "orbit-1" || len(m.Nodes) > 256 || len(m.Issuer) == 0 {
		return errArchive
	}
	ca, err := newAuthority(m.Issuer)
	if err != nil {
		return err
	}
	sim, err := mergeSettings(nil, m.Simulation, false)
	if err != nil {
		return err
	}
	live, err := mergeSettings(nil, m.Live, true)
	if err != nil {
		return err
	}
	nodes := map[string]*node{}
	for _, reg := range m.Nodes {
		if !reg.valid() || nodes[reg.ID] != nil {
			return errArchive
		}
		if reg.State != "revoked" {
			reg.State = "paused"
		}
		nodes[reg.ID] = &node{registration: reg}
	}
	h := d.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	d.store.mu.Lock()
	defer d.store.mu.Unlock()
	h.live.mu.Lock()
	defer h.live.mu.Unlock()
	if len(h.nodes) != 0 || d.state.Revision != 0 || h.live.state.Revision != 0 {
		return errOccupied
	}
	tx, err := h.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE issuer SET identity=? WHERE id=1", ca.encode()); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE simulation_settings SET revision=1,settings=? WHERE id=1", string(sim)); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE live_settings SET revision=1,settings=? WHERE id=1", string(live)); err != nil {
		return err
	}
	for _, n := range nodes {
		raw, _ := json.Marshal(n.registration)
		if _, err = tx.Exec("INSERT INTO collectors VALUES(?,?)", n.ID, string(raw)); err != nil {
			return err
		}
	}
	now := time.Now().UTC()
	for {
		var item savedMinute
		err := dec.Decode(&item)
		if err == io.EOF {
			break
		}
		p := item.Sample
		if err != nil || nodes[item.ID] == nil || (p.RX == nil) != (p.TX == nil) || p.Time%60 != 0 || p.Time > now.Unix() || p.Coverage < 0 {
			return errArchive
		}
		if p.Time < now.Add(-retention).Unix() {
			continue
		}
		raw, _ := json.Marshal(p)
		if _, err = tx.Exec("INSERT INTO minutes VALUES(?,?,?)", item.ID, p.Time, string(raw)); err != nil {
			return err
		}
	}
	if limited.N <= 0 {
		return errArchive
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	h.ca = ca
	h.nodes = nodes
	h.invites = map[string]invitation{}
	for profile, state := range map[*store]json.RawMessage{d.store: sim, h.live: live} {
		profile.state = snapshot{1, state}
		close(profile.changed)
		profile.changed = make(chan struct{})
	}
	h.notify()
	return nil
}
