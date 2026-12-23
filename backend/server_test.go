package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func testDashboard(t *testing.T, dir string) (*httptest.Server, string, *dashboard) {
	t.Helper()
	key, err := dashboardKey(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	db, err := openStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	app := &dashboard{auth: &auth{key: key, sessions: map[string]time.Time{}, failures: map[string]attempts{}}, store: db}
	handler, err := app.handler(os.DirFS("../frontend"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close(); db.db.Close() })
	return srv, key, app
}

func viewer(t *testing.T, s *httptest.Server, key string) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Transport: s.Client().Transport, Jar: jar, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if key != "" {
		r, err := c.PostForm(s.URL+"/login", url.Values{"key": {key}})
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if r.StatusCode != 303 || len(r.Cookies()) != 1 {
			t.Fatal("login failed")
		}
		cookie := r.Cookies()[0]
		if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" || cookie.Domain != "" {
			t.Fatal("insecure cookie")
		}
	}
	return c
}

func request(t *testing.T, c *http.Client, method, endpoint, body string, want int) string {
	t.Helper()
	req, err := http.NewRequest(method, endpoint, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s %s got %d expected %d", method, req.URL.Path, res.StatusCode, want)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("response could be cached")
	}
	return string(data)
}

func TestAccess(t *testing.T) {
	s, key, app := testDashboard(t, t.TempDir())
	guest := viewer(t, s, "")
	home := request(t, guest, "GET", s.URL+"/", "", 200)
	if !strings.Contains(home, "Dashboard key") || strings.Contains(home, key) || strings.Contains(home, "orbit-config") {
		t.Fatal("invalid guest page")
	}
	request(t, guest, "GET", s.URL+"/healthz", "", 204)
	request(t, guest, "GET", s.URL+"/api/settings", "", 401)
	request(t, guest, "GET", s.URL+"/api/events", "", 401)
	request(t, guest, "PATCH", s.URL+"/api/settings", "{}", 401)
	request(t, guest, "GET", s.URL+"/data/dashboard.key", "", 404)
	request(t, guest, "POST", s.URL+"/login?key="+key, "", 401)
	c := viewer(t, s, key)
	home = request(t, c, "GET", s.URL+"/", "", 200)
	if strings.Contains(home, key) || !strings.Contains(home, "orbit-config") || !strings.Contains(home, "/sync.js") {
		t.Fatal("missing bootstrap or leaked secret")
	}
	api := s.URL + "/api/settings"
	req, _ := http.NewRequest("PATCH", api, strings.NewReader("{}"))
	req.Header.Set("Origin", "https://other.invalid")
	req.Header.Set("Content-Type", "application/json")
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 403 {
		t.Fatalf("cross-origin response %d", r.StatusCode)
	}
	request(t, c, "PATCH", api, "", 415)
	request(t, c, "PATCH", api, strings.Repeat("x", settingsLimit+1), 413)
	request(t, c, "PATCH", api, `{"projection":"map","rpc":true}`, 400)
	request(t, c, "PATCH", api, `{"projection":"<script>"}`, 400)
	if body := request(t, c, "GET", api, "", 200); !strings.Contains(body, `"revision":0`) {
		t.Fatal("invalid patch changed state")
	}
	request(t, c, "POST", s.URL+"/logout", "", 303)
	request(t, c, "GET", api, "", 401)
	if len(app.sessions) != 0 {
		t.Fatal("session survived logout")
	}
	for i := 0; i < 10; i++ {
		request(t, guest, "POST", s.URL+"/login", "", 401)
	}
	request(t, guest, "POST", s.URL+"/login", "", 429)
}

func TestTwoViewersAndRestart(t *testing.T) {
	dir := t.TempDir()
	s, key, app := testDashboard(t, dir)
	a, b := viewer(t, s, key), viewer(t, s, key)
	res, err := b.Get(s.URL + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	stream := bufio.NewReader(res.Body)
	read := func(revision int64) string {
		t.Helper()
		line, err := stream.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		var state snapshot
		if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &state) != nil || state.Revision != revision {
			t.Fatal("unexpected event")
		}
		if end, _ := stream.ReadString('\n'); end != "\n" {
			t.Fatal("bad frame")
		}
		return string(state.Settings)
	}
	if read(0) != "{}" {
		t.Fatal("unclean start")
	}
	endpoint := s.URL + "/api/settings"
	patch := `{"palette":{"BTC":"#123456"},"markers":"boats","pollMs":500}`
	request(t, a, "PATCH", endpoint, patch, 200)
	if !strings.Contains(read(1), "boats") {
		t.Fatal("missing update")
	}
	request(t, a, "PATCH", endpoint, patch, 200)
	request(t, b, "PATCH", endpoint, `{"palette":{"XMR":"#abcdef"},"mining":false}`, 200)
	state := read(2)
	if !strings.Contains(state, "#123456") || !strings.Contains(state, "#abcdef") || !strings.Contains(state, `"mining":false`) {
		t.Fatal("lost edits")
	}
	if !strings.Contains(request(t, a, "GET", endpoint, "", 200), state) {
		t.Fatal("viewers disagree")
	}
	res.Body.Close()
	s.CloseClientConnections()
	app.db.Close()
	next, same, _ := testDashboard(t, dir)
	if same != key {
		t.Fatal("access key changed")
	}
	request(t, a, "GET", next.URL+"/api/settings", "", 401)
	if !strings.Contains(request(t, viewer(t, next, key), "GET", next.URL+"/", "", 200), state) {
		t.Fatal("missing saved settings")
	}
	changed, err := dashboardKey(dir, true)
	if err != nil || changed == key {
		t.Fatal("key rotation failed")
	}
}

func TestConcurrentWrites(t *testing.T) {
	s, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	var workers sync.WaitGroup
	for i, coin := range []string{"BTC", "XMR", "XRP"} {
		workers.Go(func() {
			if _, err := s.update([]byte(fmt.Sprintf(`{"palette":{"%s":"#12345%d"}}`, coin, i))); err != nil {
				t.Error(err)
			}
		})
	}
	workers.Wait()
	state, _ := s.current()
	if state.Revision != 3 || strings.Count(string(state.Settings), "#") != 3 {
		t.Fatal("lost concurrent patch")
	}
	s.db.Close()
	if _, err = s.update([]byte(`{"rate":2}`)); err == nil {
		t.Fatal("failed write accepted")
	}
	if current, _ := s.current(); current.Revision != 3 {
		t.Fatal("published failed write")
	}
}
