package main

import (
	"crypto/tls"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed login.html
var loginHTML string

//go:embed sync.js
var syncJS []byte

type dashboard struct {
	*auth
	*store
	hub *hub
}

//go:embed admin.js
var adminJS []byte

//go:embed admin.css
var adminCSS []byte

//go:embed feed.js
var feedJS []byte

//go:embed live.js
var liveJS []byte

func (d *dashboard) profile(r *http.Request) *store {
	if strings.HasPrefix(r.URL.Path, "/api/live/") {
		return d.hub.live
	}
	return d.store
}
func (d *dashboard) guard(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !d.signedIn(r) {
			http.Error(w, "sign in required", 401)
			return
		}
		f(w, r)
	}
}

func (d *dashboard) handler(frontend fs.FS) (http.Handler, error) {
	html, err := fs.ReadFile(frontend, "index.html")
	if err != nil {
		return nil, err
	}
	if d.hub == nil {
		d.hub, err = openHub(d.db, frontend, os.Getenv("ORBIT_GEO_DB"))
		if err != nil {
			return nil, err
		}
	}
	before, after, ok := strings.Cut(string(html), `<script src="earth.js">`)
	if !ok {
		return nil, errors.New("missing dashboard scripts")
	}
	end := strings.TrimSuffix(strings.TrimSpace(after), "</html>")
	before = strings.Replace(before, "<header>", `<link rel="stylesheet" href="/admin.css"><header>`, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", d.login)
	mux.HandleFunc("POST /logout", d.logout)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	page := func(w http.ResponseWriter, r *http.Request) {
		if !d.signedIn(r) {
			loginPage(w, 200, "")
			return
		}
		mode := "simulation"
		profile := d.store
		scripts := `<script src="/sync.js"></script>`
		if r.URL.Path == "/live" {
			profile = d.hub.live
			mode = "live"
			scripts += `<script src="/feed.js"></script><script src="/live.js"></script>`
		} else if r.URL.RawQuery == "" && d.hub.hasNodes() {
			http.Redirect(w, r, "/live", http.StatusSeeOther)
			return
		}
		scripts += `<script src="/admin.js"></script></html>`
		state, _ := profile.current()
		config, _ := json.Marshal(M{"mode": mode, "revision": state.Revision, "settings": state.Settings})
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `%s<script type="application/json" id="orbit-config">%s</script><script src="earth.js">%s`, before, config, end+scripts)
	}
	mux.HandleFunc("GET /{$}", page)
	mux.HandleFunc("GET /live", page)
	for path, data := range map[string][]byte{"admin.js": adminJS, "admin.css": adminCSS, "live.js": liveJS, "feed.js": feedJS} {
		mux.HandleFunc("GET /"+path, func(w http.ResponseWriter, r *http.Request) {
			if path == "admin.css" {
				w.Header().Set("Content-Type", "text/css")
			} else {
				w.Header().Set("Content-Type", "text/javascript")
			}
			w.Write(data)
		})
	}
	mux.HandleFunc("GET /api/live", d.guard(d.liveFeed))
	mux.HandleFunc("GET /api/live/settings", d.settings)
	mux.HandleFunc("PATCH /api/live/settings", d.settings)
	mux.HandleFunc("GET /api/live/events", d.events)
	mux.HandleFunc("GET /api/nodes", d.guard(d.admin))
	mux.HandleFunc("POST /api/invite", d.guard(d.admin))
	mux.HandleFunc("POST /api/node", d.guard(d.admin))
	mux.HandleFunc("GET /api/history", d.guard(d.history))
	mux.HandleFunc("POST /api/backup", d.guard(d.backup))
	mux.HandleFunc("POST /api/restore", d.guard(d.restore))
	mux.HandleFunc("GET /index.html", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusSeeOther) })
	mux.HandleFunc("GET /sync.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(syncJS)
	})
	mux.HandleFunc("GET /api/events", d.events)
	mux.HandleFunc("GET /api/settings", d.settings)
	mux.HandleFunc("PATCH /api/settings", d.settings)
	files, err := fs.ReadDir(frontend, ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range files {
		file := entry.Name()
		if !entry.Type().IsRegular() || strings.HasPrefix(file, ".") || (filepath.Ext(file) != ".js" && filepath.Ext(file) != ".css" && file != "font.woff2" && file != "font-license.txt") {
			continue
		}
		switch file {
		case "admin.js", "sync.js", "feed.js", "live.js", "admin.css":
			continue
		}
		if _, err := fs.Stat(frontend, file); err != nil {
			return nil, err
		}
		mux.HandleFunc("GET /"+file, func(w http.ResponseWriter, r *http.Request) { http.ServeFileFS(w, r, frontend, file) })
	}
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		protected.ServeHTTP(w, r)
	}), nil
}

func (d *dashboard) settings(w http.ResponseWriter, r *http.Request) {
	if !d.signedIn(r) {
		http.Error(w, "sign in required", 401)
		return
	}
	var state snapshot
	if r.Method == http.MethodPatch {
		typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if typ != "application/json" {
			http.Error(w, "expected JSON", 415)
			return
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, settingsLimit))
		if err != nil {
			http.Error(w, "invalid or oversized request", 413)
			return
		}
		state, err = d.profile(r).update(data)
		// Appearance and map filters have no effect on local node polling.
		if err == nil && d.profile(r).live {
			var control struct {
				Poll int `json:"pollMs"`
			}
			if json.Unmarshal(data, &control) == nil && control.Poll != 0 {
				d.hub.mu.Lock()
				d.hub.signalPoll()
				d.hub.mu.Unlock()
			}
		}
		if errors.Is(err, errInvalidSettings) {
			http.Error(w, "invalid settings", 400)
			return
		}
		if err != nil {
			http.Error(w, "could not save settings", 500)
			return
		}
	} else {
		state, _ = d.profile(r).current()
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(state)
}

func (d *dashboard) events(w http.ResponseWriter, r *http.Request) {
	if !d.signedIn(r) {
		http.Error(w, "sign in required", 401)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if r.Method == http.MethodHead {
		return
	}
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	controller := http.NewResponseController(w)
	defer controller.SetWriteDeadline(time.Time{})
	last := int64(-1)
	for {
		controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if !d.signedIn(r) {
			io.WriteString(w, "event: expired\ndata: {}\n\n")
			return
		}
		state, changed := d.profile(r).current()
		message := ": heartbeat\n\n"
		if state.Revision != last {
			data, _ := json.Marshal(state)
			message = "data: " + string(data) + "\n\n"
			last = state.Revision
		}
		if _, err := io.WriteString(w, message); err != nil || controller.Flush() != nil {
			return
		}
		controller.SetWriteDeadline(time.Time{})
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		case <-ticker.C:
		}
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
func run() error {
	dir := env("ORBIT_DATA", "data")
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if len(os.Args) > 2 || (cmd != "key" && cmd != "rotate-key" && cmd != "serve") {
		return errors.New("usage: orbit [serve|key|rotate-key]")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	key, err := dashboardKey(dir, cmd == "rotate-key")
	if err != nil {
		return err
	}
	switch cmd {
	case "key":
		fmt.Println(key)
		return nil
	case "rotate-key":
		fmt.Println("Restart Orbit to activate the new key and revoke sessions.")
		return nil
	}
	pair, err := loadTLS(dir, os.Getenv("ORBIT_HOSTS"), os.Getenv("ORBIT_TLS_CERT"), os.Getenv("ORBIT_TLS_KEY"))
	if err != nil {
		return err
	}
	db, err := openStore(dir)
	if err != nil {
		return err
	}
	defer db.db.Close()
	app := dashboard{auth: &auth{key: key, sessions: make(map[string]time.Time), failures: make(map[string]attempts)}, store: db}
	handler, err := app.handler(os.DirFS("frontend"))
	if err != nil {
		return err
	}
	server := http.Server{Addr: env("ORBIT_LISTEN", "localhost:8443"), Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 90 * time.Second,
		MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0),
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}}}
	agents := http.Server{Addr: env("ORBIT_COLLECTOR_LISTEN", "localhost:8444"), Handler: app.hub.collectorMux(), TLSConfig: app.hub.collectorTLS(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384, ErrorLog: server.ErrorLog}
	listener, err := net.Listen("tcp", agents.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	log.Printf("Orbit HTTPS certificate SHA-256 %s", fingerprint(pair))
	log.Printf("Orbit collector CA SHA-256 %s", digest(app.hub.ca.root.Raw))
	failed := make(chan error, 2)
	go func() { failed <- agents.ServeTLS(listener, "", "") }()
	go func() { failed <- server.ListenAndServeTLS("", "") }()
	go app.hub.maintain()
	return <-failed
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
