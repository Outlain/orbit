package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) M {
	t.Helper()
	var examples struct{ Examples []M }
	data, err := os.ReadFile("../shared/node-snapshot.schema.json")
	if err != nil || json.Unmarshal(data, &examples) != nil {
		t.Fatal("missing example")
	}
	return examples.Examples[0]
}
func fakeRegistration() registration {
	return registration{ID: randomHex(), Name: "Test collector", Coin: "BTC", KeyHash: digest([]byte(randomHex())), State: "active", Created: time.Now().UTC(), Expires: time.Now().Add(renewBefore)}
}
func addTestNode(t *testing.T, d *dashboard) *node {
	t.Helper()
	r := fakeRegistration()
	if err := d.hub.saveRegistration(r); err != nil {
		t.Fatal(err)
	}
	return d.hub.nodes[r.ID]
}
func TestLiveIsolationAndAuthorization(t *testing.T) {
	s, key, d := testDashboard(t, t.TempDir())
	guest, user := viewer(t, s, ""), viewer(t, s, key)
	for _, path := range []string{"live", "nodes", "history", "live/settings", "live/events"} {
		request(t, guest, "GET", s.URL+"/api/"+path, "", 401)
	}
	for _, path := range []string{"invite", "node", "backup", "restore"} {
		request(t, guest, "POST", s.URL+"/api/"+path, "{}", 401)
	}
	request(t, user, "PATCH", s.URL+"/api/live/settings", `{"dotSpeed":4}`, 200)
	if strings.Contains(request(t, user, "GET", s.URL+"/api/settings", "", 200), "dotSpeed") {
		t.Fatal("live edit changed simulation")
	}
	n := addTestNode(t, d)
	request(t, user, "GET", s.URL+"/", "", 303)
	if !strings.Contains(request(t, user, "GET", s.URL+"/live", "", 200), `"mode":"live"`) {
		t.Fatal("missing live mode")
	}
	if strings.Contains(request(t, user, "GET", s.URL+"/?simulation=1", "", 200), "/live.js") {
		t.Fatal("live code in offline mode")
	}
	request(t, user, "POST", s.URL+"/api/node", `{"id":"`+n.ID+`","action":"poll","poll_ms":1}`, 400)
	request(t, user, "POST", s.URL+"/api/node", `{"id":"`+n.ID+`","action":"exec"}`, 400)
	request(t, user, "POST", s.URL+"/api/node", `{"id":"`+n.ID+`","action":"revoke"}`, 200)
	request(t, user, "POST", s.URL+"/api/node", `{"id":"`+n.ID+`","action":"resume"}`, 404)
}
func TestEnrollmentLifecycle(t *testing.T) {
	_, _, d := testDashboard(t, t.TempDir())
	h := d.hub
	agentKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{"ignored.invalid"}}, agentKey)
	if err != nil {
		t.Fatal(err)
	}
	code := randomHex()
	call := func(path string, cert *x509.Certificate, want int) *x509.Certificate {
		body, _ := json.Marshal(M{"coin": "BTC", "code": code, "csr": string(pemValue("CERTIFICATE REQUEST", csr))})
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if cert != nil {
			req.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{cert, h.ca.root}}}
		}
		w := httptest.NewRecorder()
		h.collectorMux().ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("expected %d got %d", want, w.Code)
		}
		if want != 200 {
			return nil
		}
		var result struct{ Certificate, ID string }
		if json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal("invalid grant")
		}
		block, _ := pem.Decode([]byte(result.Certificate))
		leaf, err := x509.ParseCertificate(block.Bytes)
		if err != nil || leaf.Subject.CommonName != result.ID || len(leaf.DNSNames) > 0 || leaf.IsCA || leaf.CheckSignatureFrom(h.ca.root) != nil {
			t.Fatal("bad issued certificate")
		}
		return leaf
	}
	h.invites[digest([]byte(code))] = invitation{"test", "BTC", time.Now().Add(-time.Second)}
	call("/pair", nil, 403)
	h.invites[digest([]byte(code))] = invitation{"test", "BTC", time.Now().Add(time.Minute)}
	leaf := call("/pair", nil, 200)
	call("/pair", nil, 403)
	call("/renew", nil, 403)
	renewed := call("/renew", leaf, 200)
	if renewed.Equal(leaf) || renewed.Subject.CommonName != leaf.Subject.CommonName {
		t.Fatal("renewal lost identity")
	}
	reg := h.nodes[leaf.Subject.CommonName].registration
	reg.State = "revoked"
	if err = h.saveRegistration(reg); err != nil {
		t.Fatal(err)
	}
	call("/renew", renewed, 403)
}
func TestDeltaAndPrivacy(t *testing.T) {
	sample := fixture(t)
	id := textOf(sample["node_id"])
	raw, err := (frame{Type: "snapshot", Snapshot: sample}).next(nil, id, "BTC")
	if err != nil {
		t.Fatal(err)
	}
	peers := array(object(raw["peers"])["items"])
	first := object(peers[0])
	change := frame{Type: "delta", Closed: []string{textOf(first["id"])}, Sampled: time.Now().UTC().Format(time.RFC3339Nano)}
	next, err := change.next(raw, id, "BTC")
	if err != nil || len(array(object(next["peers"])["items"])) != len(peers)-1 {
		t.Fatal("delta failed")
	}
	if _, err = change.next(next, id, "BTC"); err == nil {
		t.Fatal("duplicate close accepted")
	}
	if _, err = change.next(nil, id, "BTC"); err == nil {
		t.Fatal("missing baseline accepted")
	}
	if _, err = (frame{Type: "snapshot", Snapshot: sample}).next(nil, id, "XMR"); err == nil {
		t.Fatal("wrong network accepted")
	}
	private := randomHex()
	first["ip"] = private
	object(object(raw["origin"])["ipv4"])["ip"] = private
	g := &locator{centers: map[string][2]float64{"ZZ": {3, 4}}}
	safe, _ := json.Marshal(g.clean(raw))
	if bytes.Contains(safe, []byte(private)) {
		t.Fatal("address leaked")
	}
	var rec record
	rec.Country.Code = "ZZ"
	if g.place(rec)["precision"] != "country" {
		t.Fatal("missing country fallback")
	}
	rec.City.Names = map[string]string{"en": "Example"}
	rec.Location.Latitude = new(float64)
	rec.Location.Longitude = new(float64)
	if g.place(rec)["precision"] != "city" {
		t.Fatal("missing city")
	}
}
func TestHistoryAndBackup(t *testing.T) {
	s, key, d := testDashboard(t, t.TempDir())
	ctx := viewer(t, s, key)
	n := addTestNode(t, d)
	retired := addTestNode(t, d).registration
	retired.State = "revoked"
	if err := d.hub.saveRegistration(retired); err != nil {
		t.Fatal(err)
	}
	prefs, err := json.Marshal(M{"globe": "#123abc", "groupBy": "custom", "groups": M{n.ID: "Standby"}, "nodeColors": M{n.ID: "#cd73ff"}, "hiddenNodes": M{n.ID: true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.hub.live.update(prefs); err != nil {
		t.Fatal(err)
	}
	if _, err := d.update([]byte(`{"markers":"boats","groupBy":"coin","groups":{"XMR":"Demo"}}`)); err != nil {
		t.Fatal(err)
	}
	data := fixture(t)
	at := time.Now().UTC().Truncate(time.Minute)
	n.history.observe(data, at.Add(-3*time.Second))
	rx := object(data["traffic"])
	rx["rx_bytes"] = "670830"
	n.history.observe(data, at.Add(-2*time.Second))
	rx["rx_bytes"] = "2"
	n.history.observe(data, at.Add(-time.Second))
	if _, err := d.db.Exec("INSERT INTO minutes VALUES(?,?,?)", n.ID, at.Add(-31*24*time.Hour).Unix(), "{}"); err != nil {
		t.Fatal(err)
	}
	if err := d.hub.flush(at); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := d.db.QueryRow("SELECT count(*) FROM minutes").Scan(&count); err != nil || count != 1 {
		t.Fatal("retention")
	}
	result := request(t, ctx, "GET", s.URL+"/api/history?id="+n.ID+"&hours=24", "", 200)
	if !strings.Contains(result, `"rx":30`) || strings.Contains(result, "ip\"") {
		t.Fatal("counter discontinuity or address in history")
	}
	password := newToken()
	body, err := d.exportArchive(password, true)
	if err != nil || bytes.Contains(body, []byte(n.Name)) || bytes.Contains(body, []byte(key)) {
		t.Fatal("archive export error")
	}
	_, otherKey, other := testDashboard(t, t.TempDir())
	if err = other.importArchive(bytes.NewReader(body), newToken()); err == nil {
		t.Fatal("wrong password accepted")
	}
	if err = other.importArchive(bytes.NewReader(body[:len(body)-1]), password); err == nil {
		t.Fatal("truncation accepted")
	}
	if other.hub.hasNodes() || other.state.Revision != 0 {
		t.Fatal("failed restore mutated state")
	}
	if err = other.importArchive(bytes.NewReader(body), password); err != nil {
		t.Fatal(err)
	}
	if other.hub.nodes[n.ID].State != "paused" || other.hub.nodes[retired.ID].State != "revoked" || !d.hub.ca.root.Equal(other.hub.ca.root) || other.key != otherKey {
		t.Fatal("unsafe restore")
	}
	if !bytes.Equal(other.state.Settings, d.state.Settings) || !bytes.Equal(other.hub.live.state.Settings, d.hub.live.state.Settings) {
		t.Fatal("preferences lost")
	}
	if err = other.db.QueryRow("SELECT count(*) FROM minutes").Scan(&count); err != nil || count != 1 {
		t.Fatal("history lost")
	}
	if err = other.importArchive(bytes.NewReader(body), password); err != errOccupied {
		t.Fatal("overwrite allowed")
	}
}

// An optional test database stays outside the repository. Look up a location
// from the fixture itself and verify the browser projection omits its IP.
func TestLocalMMDB(t *testing.T) {
	path := os.Getenv("ORBIT_TEST_MMDB")
	if path == "" {
		t.Skip("set ORBIT_TEST_MMDB to a MaxMind City test database")
	}
	g, err := openLocator(os.DirFS("../frontend"), path)
	if err != nil {
		t.Fatal(err)
	}
	defer g.reader.Close()
	if err = g.reader.Verify(); err != nil {
		t.Fatal(err)
	}
	count := 0
	for row := range g.reader.Networks() {
		if row.Err() != nil {
			t.Fatal(row.Err())
		}
		addr := row.Prefix().Addr().Unmap()
		network := "ipv6"
		if addr.Is4() {
			network = "ipv4"
		}
		result := g.sanitize(M{"ip": addr.String()}, network)
		if result["ip"] != nil {
			t.Fatal("address retained")
		}
		if object(result["location"])["precision"] == "city" {
			return
		}
		count++
		if count > 1000 {
			break
		}
	}
	t.Fatal("no city resolved")
}
