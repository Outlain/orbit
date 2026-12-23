package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// This name identifies the private collector listener irrespective of the LAN
// hostname used to reach it. It is never resolved by the agent.
const collectorName = "collector.orbit.invalid"
const renewalWindow = 30 * 24 * time.Hour
const identityFile = "identity.json"

var invalidIdentity = errors.New("invalid or expired collector identity")
var invalidTrust = errors.New("collector service trust check failed")
var nodeIDPattern = regexp.MustCompile("^[0-9a-f]{24}$")

type grant struct {
	ID          string `json:"id"`
	Certificate string `json:"certificate"`
	CA          string `json:"ca"`
}
type identity struct {
	grant
	Key  string `json:"key"`
	Coin string `json:"coin"`
}

func fingerprint(s string) ([]byte, error) {
	d, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(s), ":", ""))
	if err != nil || len(d) != sha256.Size {
		return nil, invalidTrust
	}
	return d, nil
}

func certPool(ca *x509.Certificate) *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	return pool
}

func pinnedTLS(pin []byte) *tls.Config {
	// During enrollment the CA is not on disk yet. Replace the system trust
	// roots with the exact pinned issuer and still perform full server checks.
	return &tls.Config{MinVersion: tls.VersionTLS13, ServerName: collectorName, InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			chain := cs.PeerCertificates
			if len(chain) != 2 || !chain[1].IsCA {
				return invalidTrust
			}
			sum := sha256.Sum256(chain[1].Raw)
			if !bytes.Equal(sum[:], pin) {
				return invalidTrust
			}
			_, err := chain[0].Verify(x509.VerifyOptions{Roots: certPool(chain[1]), DNSName: collectorName})
			if err != nil {
				return invalidTrust
			}
			return nil
		}}
}
func (id *identity) root() (*x509.Certificate, error) {
	b, _ := pem.Decode([]byte(id.CA))
	if b == nil || b.Type != "CERTIFICATE" {
		return nil, invalidIdentity
	}
	c, err := x509.ParseCertificate(b.Bytes)
	if err != nil || !c.IsCA {
		return nil, invalidIdentity
	}
	return c, nil
}
func (id *identity) tlsConfig() (*tls.Config, error) {
	ca, err := id.root()
	if err != nil || !nodeIDPattern.MatchString(id.ID) {
		return nil, invalidIdentity
	}
	cert, err := tls.X509KeyPair([]byte(id.Certificate), []byte(id.Key))
	if err != nil || len(cert.Certificate) != 1 {
		return nil, invalidIdentity
	}
	cert.Leaf, err = x509.ParseCertificate(cert.Certificate[0])
	if err != nil || cert.Leaf.Subject.CommonName != id.ID || cert.Leaf.IsCA {
		return nil, invalidIdentity
	}
	roots := certPool(ca)
	_, err = cert.Leaf.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
	if err != nil {
		return nil, invalidIdentity
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, ServerName: collectorName, RootCAs: roots, Certificates: []tls.Certificate{cert}}, nil
}

func transport(conf *tls.Config) *http.Client {
	return &http.Client{Transport: &http.Transport{TLSClientConfig: conf, TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: 10 * time.Second, MaxResponseHeaderBytes: 32768},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func requestCert(ctx context.Context, endpoint string, conf *tls.Config, key *ecdsa.PrivateKey, form map[string]string) (grant, error) {
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return grant{}, err
	}
	form["csr"] = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))
	body, err := json.Marshal(form)
	if err != nil {
		return grant{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return grant{}, invalidTrust
	}
	req.Header.Set("Content-Type", "application/json")
	client := transport(conf)
	defer client.CloseIdleConnections()
	res, err := client.Do(req)
	if err != nil {
		return grant{}, errors.New("check collector address, CA fingerprint and clocks")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		return grant{}, fmt.Errorf("certificate request refused (HTTP %d)", res.StatusCode)
	}
	var g grant
	if json.NewDecoder(io.LimitReader(res.Body, 32768)).Decode(&g) != nil {
		return grant{}, invalidIdentity
	}
	return g, nil
}

func pair(ctx context.Context, cfg config, dir, fp, code string) error {
	if _, err := os.Lstat(filepath.Join(dir, identityFile)); !errors.Is(err, os.ErrNotExist) {
		return errors.New("identity exists or state directory is inaccessible")
	}
	pin, err := fingerprint(fp)
	if err != nil {
		return err
	}
	if code == "" || len(code) > 512 {
		return errors.New("invalid invitation")
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	g, err := requestCert(ctx, cfg.Dashboard+"/pair", pinnedTLS(pin), key, map[string]string{"code": code, "coin": cfg.Node.Coin})
	if err != nil {
		return err
	}
	id := identity{g, string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})), cfg.Node.Coin}
	ca, err := id.root()
	if err != nil {
		return err
	}
	sum := sha256.Sum256(ca.Raw)
	if !bytes.Equal(pin, sum[:]) {
		return invalidTrust
	}
	return id.save(dir, true)
}

func renew(ctx context.Context, endpoint, dir string, prior identity, conf *tls.Config) error {
	key, ok := conf.Certificates[0].PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return invalidIdentity
	}
	g, err := requestCert(ctx, endpoint+"/renew", conf, key, map[string]string{})
	if err != nil {
		return err
	}
	if g.ID != prior.ID || g.CA != prior.CA {
		return invalidTrust
	}
	prior.grant = g
	fresh, err := prior.tlsConfig()
	if err != nil || !fresh.Certificates[0].Leaf.NotAfter.After(conf.Certificates[0].Leaf.NotAfter) {
		return invalidIdentity
	}
	return prior.save(dir, false)
}

func loadIdentity(dir string) (identity, error) {
	path := filepath.Join(dir, identityFile)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 65536 {
		return identity{}, invalidIdentity
	}
	data, err := os.ReadFile(path)
	var id identity
	if err != nil || json.Unmarshal(data, &id) != nil {
		return identity{}, invalidIdentity
	}
	return id, nil
}

func (id *identity) save(dir string, first bool) error {
	if _, err := id.tlsConfig(); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".identity-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(id)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	path := filepath.Join(dir, identityFile)
	if first {
		return os.Link(f.Name(), path)
	}
	return os.Rename(f.Name(), path)
}
