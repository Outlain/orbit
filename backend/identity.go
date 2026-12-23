package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net/http"
	"time"
)

// A separate root anchors the agent channel. Replacing the browser certificate
// has no effect on paired nodes. Only the dashboard holds this signing key.
const collectorName = "collector.orbit.invalid"

type authority struct {
	root   *x509.Certificate
	key    *ecdsa.PrivateKey
	server tls.Certificate
}

func pemValue(label string, data []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: label, Bytes: data})
}
func (a *authority) encode() []byte {
	k, _ := x509.MarshalECPrivateKey(a.key)
	return append(pemValue("CERTIFICATE", a.root.Raw), pemValue("EC PRIVATE KEY", k)...)
}

var invalidIdentity = errors.New("invalid collector identity")

func newAuthority(raw []byte) (*authority, error) {
	a := new(authority)
	now := time.Now()
	if raw == nil {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		tmpl := &x509.Certificate{Subject: pkix.Name{CommonName: "Orbit collector CA"}, IsCA: true, MaxPathLenZero: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, NotBefore: now.Add(-5 * time.Minute), NotAfter: now.AddDate(10, 0, 0)}
		der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
		if err != nil {
			return nil, err
		}
		a.root, err = x509.ParseCertificate(der)
		if err != nil {
			return nil, err
		}
		a.key = key
	} else {
		pair, err := tls.X509KeyPair(raw, raw)
		if err != nil {
			return nil, invalidIdentity
		}
		a.key, _ = pair.PrivateKey.(*ecdsa.PrivateKey)
		a.root, err = x509.ParseCertificate(pair.Certificate[0])
		if err != nil || a.key == nil || !a.root.IsCA || a.root.CheckSignatureFrom(a.root) != nil || now.Before(a.root.NotBefore) || !a.root.NotAfter.After(now) {
			return nil, invalidIdentity
		}
	}
	if err := a.rotateServer(); err != nil {
		return nil, err
	}
	return a, nil
}
func (a *authority) issue(name string, key *ecdsa.PublicKey, server bool) (*x509.Certificate, error) {
	now := time.Now()
	end := now.Add(90 * 24 * time.Hour)
	if end.After(a.root.NotAfter) {
		end = a.root.NotAfter
	}
	tmpl := &x509.Certificate{Subject: pkix.Name{CommonName: name}, NotBefore: now.Add(-5 * time.Minute), NotAfter: end,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	if server {
		tmpl.DNSNames = []string{collectorName}
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, a.root, key, a.key)
	if err != nil {
		return nil, err
	}
	return x509.ParseCertificate(der)
}
func (a *authority) rotateServer() error {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	leaf, err := a.issue(collectorName, &k.PublicKey, true)
	if err != nil {
		return err
	}
	a.server = tls.Certificate{Certificate: [][]byte{leaf.Raw, a.root.Raw}, PrivateKey: k, Leaf: leaf}
	return nil
}
func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func (h *hub) collectorTLS() *tls.Config {
	return &tls.Config{MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"}, GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
		h.mu.Lock()
		defer h.mu.Unlock()
		a := h.ca
		if time.Until(a.server.Leaf.NotAfter) < renewBefore && a.server.Leaf.NotAfter.Before(a.root.NotAfter) {
			if err := a.rotateServer(); err != nil {
				return nil, err
			}
		}
		roots := x509.NewCertPool()
		roots.AddCert(a.root)
		return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{a.server}, ClientAuth: tls.VerifyClientCertIfGiven, ClientCAs: roots, SessionTicketsDisabled: true, NextProtos: []string{"http/1.1"}}, nil
	}}
}
func (h *hub) authenticated(r *http.Request) *node {
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
		return nil
	}
	chain := r.TLS.VerifiedChains[0]
	if len(chain) != 2 || !chain[1].Equal(h.ca.root) {
		return nil
	}
	cert := chain[0]
	n := h.nodes[cert.Subject.CommonName]
	if n == nil || n.State != "active" || n.KeyHash != digest(cert.RawSubjectPublicKeyInfo) || !time.Now().Before(cert.NotAfter) {
		return nil
	}
	return n
}
func parseCSR(raw string) (*ecdsa.PublicKey, error) {
	block, rest := pem.Decode([]byte(raw))
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, invalidIdentity
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || csr.CheckSignature() != nil {
		return nil, invalidIdentity
	}
	key, ok := csr.PublicKey.(*ecdsa.PublicKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, invalidIdentity
	}
	return key, nil
}

type invitation struct {
	Name    string
	Coin    string
	Expires time.Time
}

func (h *hub) pair(w http.ResponseWriter, r *http.Request) {
	var body struct{ CSR, Code, Coin string }
	if !readJSON(w, r, &body, 8192) {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	var reg registration
	token := digest([]byte(body.Code))
	if r.URL.Path == "/pair" {
		if now.After(h.rateReset) {
			h.attempts = 0
			h.rateReset = now.Add(time.Minute)
		}
		h.attempts++
		if h.attempts > 60 {
			http.Error(w, "retry later", 429)
			return
		}
		invite, ok := h.invites[token]
		if !ok || !now.Before(invite.Expires) || body.Coin != invite.Coin || len(h.nodes) >= 256 {
			http.Error(w, "invalid or expired invitation", 403)
			return
		}
		reg = registration{ID: randomHex(), Name: invite.Name, Coin: invite.Coin, State: "active", Created: now.UTC()}
	} else {
		existing := h.authenticated(r)
		if existing == nil {
			http.Error(w, "collector certificate required", 403)
			return
		}
		reg = existing.registration
	}
	key, err := parseCSR(body.CSR)
	if err != nil {
		http.Error(w, "invalid certificate request", 400)
		return
	}
	cert, err := h.ca.issue(reg.ID, key, false)
	if err != nil {
		http.Error(w, "issuance failed", 500)
		return
	}
	hash := digest(cert.RawSubjectPublicKeyInfo)
	if reg.KeyHash != "" && reg.KeyHash != hash {
		http.Error(w, "re-pair to change identity", 403)
		return
	}
	reg.KeyHash = hash
	reg.Expires = cert.NotAfter.UTC()
	if err = h.saveRegistration(reg); err != nil {
		http.Error(w, "registration failed", 500)
		return
	}
	delete(h.invites, token)
	sendJSON(w, M{"id": reg.ID, "certificate": string(pemValue("CERTIFICATE", cert.Raw)), "ca": string(pemValue("CERTIFICATE", h.ca.root.Raw))})
}
func randomHex() string {
	var buf [12]byte
	rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}
func (h *hub) collectorMux() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /pair", h.pair)
	mux.HandleFunc("POST /renew", h.pair)
	mux.HandleFunc("GET /stream", h.stream)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("Origin") != "" {
			http.Error(w, "agent only", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
