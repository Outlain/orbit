package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	_ "modernc.org/sqlite"
)

// Snapshots are immutable. Closing changed wakes every viewer, including a
// slow one that can skip intermediate revisions and read the newest state.
type snapshot struct {
	Revision int64           `json:"revision"`
	Settings json.RawMessage `json:"settings"`
}
type store struct {
	live    bool
	mu      sync.Mutex
	db      *sql.DB
	state   snapshot
	changed chan struct{}
}

func openStore(dir string) (*store, error) {
	// This file now includes the private collector issuer. Restrict it even
	// when upgrading a v0.2.0 data volume with less restrictive permissions.
	path := filepath.Join(dir, "orbit.db")
	if info, e := os.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return nil, errors.New("orbit.db must be a regular file")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	err = f.Chmod(0600)
	f.Close()
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &store{db: db, changed: make(chan struct{})}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS simulation_settings (
 id INTEGER PRIMARY KEY CHECK(id=1), revision INTEGER NOT NULL, settings TEXT NOT NULL);
 INSERT OR IGNORE INTO simulation_settings VALUES (1,0,'{}');`)
	var saved []byte
	if err == nil {
		err = db.QueryRow("SELECT revision, settings FROM simulation_settings WHERE id=1").Scan(&s.state.Revision, &saved)
	}
	if err == nil {
		s.state.Settings, err = mergeSettings(nil, saved, false)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *store) current() (snapshot, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state, s.changed
}

func (s *store) update(patch []byte) (snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := mergeSettings(s.state.Settings, patch, s.live)
	if err != nil || bytes.Equal(next, s.state.Settings) {
		return s.state, err
	}
	revision := s.state.Revision + 1
	query := "UPDATE simulation_settings SET revision=?, settings=? WHERE id=1"
	if s.live {
		query = "UPDATE live_settings SET revision=?, settings=? WHERE id=1"
	}
	if _, err = s.db.Exec(query, revision, string(next)); err != nil {
		return s.state, err
	}
	s.state = snapshot{revision, next}
	close(s.changed)
	s.changed = make(chan struct{})
	return s.state, nil
}
