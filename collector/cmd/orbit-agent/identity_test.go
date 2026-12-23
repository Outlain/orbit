package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Outlain/orbit/collector/adapters"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestPairRenewAndStream(t *testing.T) {
	mainKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	root := &x509.Certificate{Subject: pkix.Name{CommonName: "Test collector issuer"}, IsCA: true, KeyUsage: x509.KeyUsageCertSign, BasicConstraintsValid: true, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(7 * 24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, root, root, mainKey.Public(), mainKey)
	if err != nil {
		t.Fatal(err)
	}
	root, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	before := now.Add(-time.Minute)
	server, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		DNSNames: []string{collectorName}, NotBefore: before, NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}, root, mainKey.Public(), mainKey)
	if err != nil {
		t.Fatal(err)
	}
	nodeID := sessionID()
	var pairs atomic.Int32
	secret := rand.Text()
	received := make(chan bool, 1)
	service := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pair" && len(r.TLS.VerifiedChains) == 0 {
			w.WriteHeader(403)
			return
		}
		switch r.URL.Path {
		case "/pair", "/renew":
			var in map[string]string
			if json.NewDecoder(r.Body).Decode(&in) != nil || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Origin") != "" {
				w.WriteHeader(400)
				return
			}
			until := now.Add(time.Hour)
			if r.URL.Path == "/pair" {
				pairs.Add(1)
				if in["coin"] != "BTC" || in["code"] != secret {
					w.WriteHeader(403)
					return
				}
			} else {
				until = now.Add(2 * time.Hour)
			}
			block, _ := pem.Decode([]byte(in["csr"]))
			if block == nil {
				w.WriteHeader(400)
				return
			}
			csr, e := x509.ParseCertificateRequest(block.Bytes)
			if e != nil || csr.CheckSignature() != nil {
				w.WriteHeader(400)
				return
			}
			if r.URL.Path == "/renew" && !csr.PublicKey.(*ecdsa.PublicKey).Equal(r.TLS.PeerCertificates[0].PublicKey) {
				w.WriteHeader(403)
				return
			}
			cert, e := x509.CreateCertificate(rand.Reader, &x509.Certificate{
				Subject: pkix.Name{CommonName: nodeID}, NotBefore: before, NotAfter: until, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
			}, root, csr.PublicKey, mainKey)
			if e != nil {
				w.WriteHeader(500)
				return
			}
			encode := func(raw []byte) string {
				return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}))
			}
			json.NewEncoder(w).Encode(grant{nodeID, encode(cert), encode(root.Raw)})
		case "/stream":
			ws, e := websocket.Accept(w, r, nil)
			if e != nil {
				return
			}
			defer ws.CloseNow()
			for n, ms := range []int{250, 100} {
				if wsjson.Write(r.Context(), ws, object{"type": "poll", "ms": ms}) != nil {
					return
				}
				var v object
				if wsjson.Read(r.Context(), ws, &v) != nil || v["seq"] != float64(n+1) || v["ms"] != float64(ms) {
					return
				}
				if n == 0 && v["type"] != "snapshot" || n == 1 && v["type"] != "delta" {
					return
				}
			}
			received <- true
			wsjson.Write(r.Context(), ws, object{"type": "unsupported", "ms": 100})
		default:
			w.WriteHeader(404)
		}
	}))
	service.Config.ErrorLog = log.New(io.Discard, "", 0)
	service.TLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: certPool(root), Certificates: []tls.Certificate{{Certificate: [][]byte{server, root.Raw}, PrivateKey: mainKey}}}
	service.StartTLS()
	defer service.Close()
	d := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	cfg := config{Dashboard: service.URL, Node: adapters.Config{Coin: "BTC"}}
	if pair(ctx, cfg, d, strings.Repeat("0", 64), secret) == nil || pairs.Load() != 0 {
		t.Fatal("invitation sent to wrong CA")
	}
	digest := sha256.Sum256(root.Raw)
	pin := hex.EncodeToString(digest[:])
	if err := pair(ctx, cfg, d, pin, secret); err != nil {
		t.Fatal(err)
	}
	if pair(ctx, cfg, d, pin, secret) == nil || pairs.Load() != 1 {
		t.Fatal("existing identity overwritten")
	}
	id, err := loadIdentity(d)
	if err != nil || id.ID != nodeID {
		t.Fatal("bad identity")
	}
	conf, err := id.tlsConfig()
	if err != nil {
		t.Fatal(err)
	}
	if err := renew(ctx, cfg.Dashboard, d, id, conf); err != nil {
		t.Fatal(err)
	}
	replacement, err := loadIdentity(d)
	if err != nil || id.Key != replacement.Key || id.Certificate == replacement.Certificate {
		t.Fatal("renewal changed identity or retained old cert")
	}
	conf, err = replacement.tlsConfig()
	if err != nil {
		t.Fatal(err)
	}
	err = stream(ctx, cfg, replacement, conf, fakeNode{}, startOrigins(ctx, cfg), now.Add(time.Hour))
	if !errors.Is(err, errDisconnected) || len(received) != 1 {
		t.Fatal("mTLS stream, interval or control rejection failed")
	}
	if err := os.Chmod(filepath.Join(d, identityFile), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadIdentity(d); err == nil {
		t.Fatal("unprotected identity accepted")
	}
}
