package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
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
	mu      sync.Mutex
	db      *sql.DB
	state   snapshot
	changed chan struct{}
}

func openStore(dir string) (*store, error) {
	db, err := sql.Open("sqlite", filepath.Join(dir, "orbit.db"))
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
		s.state.Settings, err = mergeSettings(nil, saved)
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
	next, err := mergeSettings(s.state.Settings, patch)
	if err != nil || bytes.Equal(next, s.state.Settings) {
		return s.state, err
	}
	revision := s.state.Revision + 1
	if _, err = s.db.Exec("UPDATE simulation_settings SET revision=?, settings=? WHERE id=1", revision, string(next)); err != nil {
		return s.state, err
	}
	s.state = snapshot{revision, next}
	close(s.changed)
	s.changed = make(chan struct{})
	return s.state, nil
}
