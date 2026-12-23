package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const renewBefore = 30 * 24 * time.Hour

func fingerprint(cert tls.Certificate) string {
	if len(cert.Certificate) == 0 {
		return ""
	}
	sum := sha256.Sum256(cert.Certificate[0])
	return strings.ReplaceAll(fmt.Sprintf("% X", sum[:]), " ", ":")
}

// Normalize the SAN set so changing case, order or duplicates won't rotate a key.
func tlsHosts(hosts string) ([]string, error) {
	if strings.TrimSpace(hosts) == "" {
		return nil, nil
	}
	var names []string
	for _, host := range strings.Split(hosts, ",") {
		host = strings.ToLower(strings.TrimSpace(host))
		if ip := net.ParseIP(host); ip != nil {
			names = append(names, ip.String())
			continue
		}
		host = strings.TrimSuffix(host, ".")
		for _, label := range strings.Split(host, ".") {
			if len(host) > 253 || len(label) == 0 || len(label) > 63 ||
				label[0] == '-' || label[len(label)-1] == '-' ||
				strings.Trim(label, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
				return nil, errors.New("ORBIT_HOSTS requires comma-separated DNS names or bare IP addresses")
			}
		}
		names = append(names, host)
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

func readTLSPair(certFile, keyFile string) (tls.Certificate, error) {
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return tls.Certificate{}, errors.New("cannot load matching HTTPS certificate and key from PEM files")
	}
	// Parse explicitly even when GODEBUG disables automatic leaf parsing.
	if pair.Leaf == nil {
		pair.Leaf, err = x509.ParseCertificate(pair.Certificate[0])
	}
	if err != nil || pair.Leaf.IsCA || len(pair.Leaf.DNSNames)+len(pair.Leaf.IPAddresses) == 0 {
		return tls.Certificate{}, errors.New("expected a server certificate with DNS or IP subject alternative names")
	}
	return pair, nil
}

func loadTLS(dir, hosts, certFile, keyFile string) (tls.Certificate, error) {
	names, err := tlsHosts(hosts)
	if err != nil {
		return tls.Certificate{}, err
	}
	if certFile != "" || keyFile != "" {
		if certFile == "" || keyFile == "" {
			return tls.Certificate{}, errors.New("configure both the HTTPS certificate and private key")
		}
		pair, err := readTLSPair(certFile, keyFile)
		if err != nil {
			return tls.Certificate{}, err
		}
		// Check validity and server usage locally. Clients decide which issuers to trust.
		roots := x509.NewCertPool()
		roots.AddCert(pair.Leaf)
		if _, err := pair.Leaf.Verify(x509.VerifyOptions{Roots: roots}); err != nil {
			return tls.Certificate{}, errors.New("custom certificate is not currently valid for HTTPS")
		}
		for _, name := range names {
			if pair.Leaf.VerifyHostname(name) != nil {
				return tls.Certificate{}, errors.New("custom certificate does not cover all ORBIT_HOSTS")
			}
		}
		return pair, nil
	}

	if !slices.Contains(names, "localhost") {
		names = append(names, "localhost")
		slices.Sort(names)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return tls.Certificate{}, errors.New("cannot create HTTPS data directory")
	}
	path := filepath.Join(dir, "https.pem")
	now := time.Now()
	info, err := os.Lstat(path)
	if err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return tls.Certificate{}, errors.New("https.pem must be a regular file accessible only by its owner")
		}
		pair, err := readTLSPair(path, path)
		if err != nil {
			return tls.Certificate{}, err
		}
		leaf := pair.Leaf
		if leaf.CheckSignature(leaf.SignatureAlgorithm, leaf.RawTBSCertificate, leaf.Signature) != nil {
			return tls.Certificate{}, errors.New("invalid self-signature in https.pem")
		}
		if now.Before(leaf.NotBefore) {
			return tls.Certificate{}, errors.New("https.pem is not yet valid, check the system clock")
		}
		previous := slices.Clone(leaf.DNSNames)
		for _, ip := range leaf.IPAddresses {
			previous = append(previous, ip.String())
		}
		slices.Sort(previous)
		if slices.Equal(names, previous) && now.Add(renewBefore).Before(leaf.NotAfter) {
			return pair, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return tls.Certificate{}, errors.New("cannot inspect https.pem")
	}
	if err := issueTLS(path, names, now); err != nil {
		return tls.Certificate{}, errors.New("cannot generate or persist self-signed HTTPS certificate")
	}
	return readTLSPair(path, path)
}

func issueTLS(path string, names []string, now time.Time) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	template := &x509.Certificate{
		Subject:               pkix.Name{CommonName: "Orbit"},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, name := range names {
		if ip := net.ParseIP(name); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, name)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}

	// Replace both halves together. CreateTemp opens the file with owner-only permissions.
	file, err := os.CreateTemp(filepath.Dir(path), ".https-*.pem")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err = pem.Encode(file, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err == nil {
		err = pem.Encode(file, &pem.Block{Type: "PRIVATE KEY", Bytes: private})
	}
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
