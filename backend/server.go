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
	"net/http"
	"os"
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
}

func (d *dashboard) handler(frontend fs.FS) (http.Handler, error) {
	html, err := fs.ReadFile(frontend, "index.html")
	if err != nil {
		return nil, err
	}
	before, after, ok := strings.Cut(string(html), `<script src="earth.js">`)
	if !ok {
		return nil, errors.New("missing dashboard scripts")
	}
	end := strings.Replace(after, "</html>", `<script src="/sync.js"></script></html>`, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /login", d.login)
	mux.HandleFunc("POST /logout", d.logout)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if !d.signedIn(r) {
			loginPage(w, 200, "")
			return
		}
		state, _ := d.current()
		config, _ := json.Marshal(state)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `%s<script type="application/json" id="orbit-config">%s</script><script src="earth.js">%s`, before, config, end)
	})
	mux.HandleFunc("GET /index.html", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/", http.StatusSeeOther) })
	mux.HandleFunc("GET /sync.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Write(syncJS)
	})
	mux.HandleFunc("GET /api/events", d.events)
	mux.HandleFunc("GET /api/settings", d.settings)
	mux.HandleFunc("PATCH /api/settings", d.settings)
	for _, file := range strings.Fields("app.js blocks.css blocks.js countries.js earth.js flat-map.js font-license.txt font.woff2 globe.js locations.css locations.js node.css origins.js polling.js") {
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
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
		if err != nil {
			http.Error(w, "invalid or oversized request", 413)
			return
		}
		state, err = d.update(data)
		if errors.Is(err, errInvalidSettings) {
			http.Error(w, "invalid settings", 400)
			return
		}
		if err != nil {
			http.Error(w, "could not save settings", 500)
			return
		}
	} else {
		state, _ = d.current()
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
		state, changed := d.current()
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
	app := dashboard{&auth{key: key, sessions: make(map[string]time.Time), failures: make(map[string]attempts)}, db}
	handler, err := app.handler(os.DirFS("frontend"))
	if err != nil {
		return err
	}
	server := http.Server{Addr: env("ORBIT_LISTEN", "localhost:8443"), Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 90 * time.Second,
		MaxHeaderBytes: 16384, ErrorLog: log.New(io.Discard, "", 0),
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{pair}}}
	log.Printf("Orbit simulation • HTTPS certificate SHA-256 %s", fingerprint(pair))
	return server.ListenAndServeTLS("", "")
}
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
