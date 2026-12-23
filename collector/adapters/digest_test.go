package adapters

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/icholy/digest"
)

func TestMoneroDigestIsolatedFromMiner(t *testing.T) {
	dir := t.TempDir()
	password, bearer := rand.Text(), rand.Text()
	passFile, tokenFile := filepath.Join(dir, "rpc-secret"), filepath.Join(dir, "miner-token")
	for path, value := range map[string]string{passFile: password, tokenFile: bearer} {
		if err := os.WriteFile(path, []byte(value+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var calls, minerCalls atomic.Int32
	challenge := digest.Challenge{Realm: "Local test", Nonce: rand.Text(), Algorithm: "MD5", QOP: []string{"auth"}}
	rpc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth == "" {
			w.Header().Set("WWW-Authenticate", challenge.String())
			w.WriteHeader(401)
			return
		}
		credentials, err := digest.ParseCredentials(auth)
		if err != nil || credentials.Username != "reader" || credentials.URI != r.URL.Path || strings.Contains(auth, password) || strings.Contains(auth, bearer) {
			t.Error("unexpected authorization on RPC request")
			w.WriteHeader(403)
			return
		}
		expected, err := digest.Digest(&challenge, digest.Options{Username: "reader", Password: password, Method: r.Method, URI: r.URL.RequestURI(), Count: credentials.Nc, Cnonce: credentials.Cnonce})
		if err != nil || credentials.Response != expected.Response {
			t.Error("invalid Digest authorization")
			w.WriteHeader(403)
			return
		}
		calls.Add(1)
		if r.URL.Path == "/json_rpc" {
			w.Write([]byte(`{"result":{"status":"OK"}}`))
		} else {
			w.Write([]byte(`{"status":"OK"}`))
		}
	}))
	defer rpc.Close()
	miner := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+bearer {
			t.Error("wrong credential on XMRig request")
		}
		minerCalls.Add(1)
		w.Header().Set("WWW-Authenticate", challenge.String())
		w.WriteHeader(401)
	}))
	defer miner.Close()
	a := fixture(t, Config{Coin: "XMR", URL: rpc.URL, User: "reader", PasswordFile: passFile, XMRigURL: miner.URL, XMRigTokenFile: tokenFile})
	for _, method := range []string{"get_info", "/get_net_stats", "get_connections"} {
		if _, err := a.rpc(t.Context(), method); err != nil {
			t.Fatal("Digest failed", method)
		}
	}
	if _, err := a.request(t.Context(), miner.URL+"/2/summary", nil); err == nil {
		t.Fatal("unexpected mining success")
	}
	if calls.Load() != 3 || minerCalls.Load() != 1 {
		t.Fatal("unexpected request count")
	}
	if err := os.Remove(passFile); err != nil {
		t.Fatal(err)
	}
	if _, err := a.rpc(t.Context(), "get_info"); err == nil {
		t.Fatal("ignored missing password file")
	}
}
