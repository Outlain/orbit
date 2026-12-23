package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Outlain/orbit/collector/adapters"
)

type origin struct {
	Status  string  `json:"status"`
	IP      *string `json:"ip"`
	Checked *string `json:"checked_at"`
}
type origins struct {
	mu       sync.RWMutex
	families [2]origin
}

func (o *origins) current() map[string]origin {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return map[string]origin{"ipv4": o.families[0], "ipv6": o.families[1]}
}
func startOrigins(ctx context.Context, c config) *origins {
	o := &origins{}
	for n, s := range []string{c.IPv4, c.IPv6} {
		if s == "" {
			o.families[n] = origin{Status: "disabled"}
			continue
		}
		now := time.Now().UTC().Format(time.RFC3339)
		o.families[n] = origin{Status: "failed", Checked: &now}
		go func() {
			ticker := time.NewTicker(10 * time.Minute)
			defer ticker.Stop()
			for {
				v := resolve(ctx, s, n == 0)
				o.mu.Lock()
				o.families[n] = v
				o.mu.Unlock()
				select {
				case <-ticker.C:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	return o
}

// Origin checks measure this VM's selected egress. They never receive peer IPs.
func resolve(ctx context.Context, source string, v4 bool) origin {
	now := time.Now().UTC().Format(time.RFC3339)
	fail := origin{Status: "failed", Checked: &now}
	var reader io.ReadCloser
	if filepath.IsAbs(source) {
		info, err := os.Stat(source)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 128 {
			return fail
		}
		reader, err = os.Open(source)
		if err != nil {
			return fail
		}
	} else {
		if !validateHTTPS(source, false) {
			return fail
		}
		network := "tcp6"
		if v4 {
			network = "tcp4"
		}
		client := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport: &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 16384, DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, network, addr)
			}}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
		if err != nil {
			return fail
		}
		resp, err := client.Do(req)
		if err != nil {
			return fail
		}
		reader = resp.Body
		if resp.StatusCode != http.StatusOK {
			reader.Close()
			return fail
		}
	}
	defer reader.Close()
	b, err := io.ReadAll(io.LimitReader(reader, 129))
	if err != nil || len(b) > 128 {
		return fail
	}
	a, err := netip.ParseAddr(strings.TrimSpace(string(b)))
	if err != nil || a.Is4() != v4 || a.Is4In6() || a.Zone() != "" || !adapters.PublicIP(a) {
		return fail
	}
	addr := a.String()
	return origin{"detected", &addr, &now}
}
