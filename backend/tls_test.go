package main

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGeneratedTLS(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	v4, v6 := net.IPv4zero.String(), net.IPv6loopback.String()
	pair, err := loadTLS(dir, "Orbit.Example., "+v4+","+v6, "", "")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "https.pem"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("expected an owner-only key pair")
	}
	cert := pair.Leaf
	if err := cert.CheckSignature(cert.SignatureAlgorithm, cert.RawTBSCertificate, cert.Signature); err != nil {
		t.Fatal("expected a self-signed certificate")
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	for _, name := range []string{"localhost", "orbit.example", v4, v6} {
		if _, err := cert.Verify(x509.VerifyOptions{Roots: roots, DNSName: name}); err != nil {
			t.Fatal("certificate does not cover configured host")
		}
	}

	sum := sha256.Sum256(cert.Raw)
	fp := fingerprint(pair)
	if strings.Count(fp, ":") != len(sum)-1 || strings.ReplaceAll(fp, ":", "") != strings.ToUpper(hex.EncodeToString(sum[:])) {
		t.Fatal("unexpected fingerprint format or digest")
	}
	again, err := loadTLS(dir, v6+",orbit.example,localhost,"+v4+",orbit.example", "", "")
	if err != nil || fingerprint(again) != fp {
		t.Fatal("equivalent names should preserve the identity across restarts")
	}
	updated, err := loadTLS(dir, "", "", "")
	if err != nil || fingerprint(updated) == fp || updated.Leaf.VerifyHostname("orbit.example") == nil {
		t.Fatal("removing hosts should rotate the certificate and remove those SANs")
	}
}

func TestTLSRenewal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "https.pem")
	if err := issueTLS(path, []string{"localhost"}, time.Now().Add(-345*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	pair, err := loadTLS(dir, "", "", "")
	if err != nil || !pair.Leaf.NotAfter.After(time.Now().Add(renewBefore)) {
		t.Fatal("expected renewal before expiration")
	}
}

func TestTLSRejectsInvalidState(t *testing.T) {
	dir := t.TempDir()
	for _, hosts := range []string{"bad:port", "https://orbit.example", "a..b", "invalid-", "remote,", "*.example"} {
		if _, err := loadTLS(dir, hosts, "", ""); err == nil {
			t.Fatal("accepted invalid host list")
		}
	}
	path := filepath.Join(dir, "https.pem")
	if err := os.WriteFile(path, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadTLS(dir, "", "", ""); err == nil {
		t.Fatal("replaced a damaged certificate without warning")
	}
	if err := issueTLS(path, []string{"localhost"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadTLS(dir, "", "", ""); err == nil {
		t.Fatal("loaded an exposed private key")
	}
}

func TestCustomTLS(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "custom.pem")
	expired := filepath.Join(dir, "expired.pem")
	names := []string{"orbit.example"}
	if err := issueTLS(path, names, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := issueTLS(expired, names, time.Now().Add(-400*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := loadTLS(dir, "orbit.example", path, path); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []struct{ hosts, cert, key string }{
		{"", path, ""},
		{"", "", path},
		{"", path, expired},
		{"", expired, expired},
		{"other.example", path, path},
	} {
		if _, err := loadTLS(dir, cfg.hosts, cfg.cert, cfg.key); err == nil {
			t.Fatal("invalid custom TLS settings were accepted")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "https.pem")); !os.IsNotExist(err) {
		t.Fatal("custom certificates must not create a generated identity")
	}
}
