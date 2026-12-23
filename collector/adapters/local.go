// Package adapters collects read-only telemetry from a single local node.
// Each instance is driven synchronously by one collector sampling loop.
package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/icholy/digest"
)

// Config is local to this machine. Do not send it to the dashboard.
type Config struct {
	Coin           string `json:"coin"`
	URL            string `json:"url"`
	CookieFile     string `json:"cookie_file,omitempty"`
	User           string `json:"user,omitempty"`
	PasswordFile   string `json:"password_file,omitempty"`
	XMRigURL       string `json:"xmrig_url,omitempty"`
	XMRigTokenFile string `json:"xmrig_token_file,omitempty"`
	P2PoolFile     string `json:"p2pool_file,omitempty"`
	DataDir        string `json:"data_dir,omitempty"`
}

var (
	errUnavailable = errors.New("local monitoring call unavailable")
	errOffline     = errors.New("local node is unreachable")
)

func localURL(raw, path string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || (u.Path != "" && u.Path != "/" && strings.TrimSuffix(u.Path, "/") != path) {
		return "", errors.New("use a local HTTP or HTTPS base URL without credentials or query parameters")
	}
	host := strings.ToLower(u.Hostname())
	ip, err := netip.ParseAddr(host)
	if host != "localhost" && (err != nil || ip.Zone() != "" || !ip.IsLoopback()) {
		return "", errors.New("monitoring endpoints must use loopback")
	}
	u.Path = ""
	return u.String(), nil
}

func New(cfg Config) (*Adapter, error) {
	path := ""
	switch cfg.Coin {
	case "BTC", "XRP":
	case "XMR":
		path = "/json_rpc"
	default:
		return nil, errors.New("expected BTC, XMR or XRP")
	}
	var err error
	if cfg.URL, err = localURL(cfg.URL, path); err != nil {
		return nil, err
	}
	if cfg.XMRigURL != "" {
		if cfg.XMRigURL, err = localURL(cfg.XMRigURL, "/2/summary"); err != nil {
			return nil, err
		}
	}
	if (cfg.User == "") != (cfg.PasswordFile == "") || strings.Contains(cfg.User, ":") || (cfg.CookieFile != "" && (cfg.User != "" || cfg.Coin != "BTC")) || (cfg.XMRigTokenFile != "" && cfg.XMRigURL == "") {
		return nil, errors.New("invalid local credential settings")
	}
	if (cfg.Coin != "XMR" && (cfg.XMRigURL != "" || cfg.P2PoolFile != "")) || (cfg.Coin != "XRP" && cfg.DataDir != "") {
		return nil, errors.New("mining inputs require XMR and data_dir requires XRP")
	}
	// Ignore proxy environment variables. Dial localhost as loopback even if
	// machine DNS is misconfigured. Refuse redirects, including local ones.
	dial := func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, errOffline
		}
		if strings.EqualFold(host, "localhost") {
			var d net.Dialer
			for _, ip := range []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback} {
				if conn, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port)); err == nil {
					return conn, nil
				}
			}
			return nil, errOffline
		}
		if !net.ParseIP(host).IsLoopback() {
			return nil, errOffline
		}
		return new(net.Dialer).DialContext(ctx, network, addr)
	}
	local := &http.Transport{DialContext: dial, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 32768}
	client := &http.Client{Timeout: 3 * time.Second, Transport: local, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if cfg.Coin == "XMR" && cfg.User != "" {
		rpc := &digest.Transport{Transport: local, Username: cfg.User,
			Digest: func(_ *http.Request, challenge *digest.Challenge, options digest.Options) (*digest.Credentials, error) {
				password, err := secret(cfg.PasswordFile)
				if err != nil {
					return nil, err
				}
				options.Password = password
				return digest.Digest(challenge, options)
			},
		}
		client.Transport = &moneroTransport{local, rpc, cfg.URL}
	}
	return &Adapter{cfg: cfg, client: client}, nil
}

// The Digest transport caches challenges by hostname. Keep XMRig requests off
// it even when both services use localhost, including on an HTTP 401.
type moneroTransport struct {
	*http.Transport
	rpc  *digest.Transport
	base string
}

func (m *moneroTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodPost && req.URL.Scheme+"://"+req.URL.Host == m.base {
		return m.rpc.RoundTrip(req)
	}
	return m.Transport.RoundTrip(req)
}

func readLocal(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errUnavailable
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errUnavailable
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, errUnavailable
	}
	return b, nil
}
func secret(path string) (string, error) {
	b, err := readLocal(path, 8192)
	text := strings.TrimRight(string(b), "\r\n")
	if err != nil || text == "" || strings.ContainsAny(text, "\r\n") {
		return "", errUnavailable
	}
	return text, nil
}

func (a *Adapter) authorize(req *http.Request, miner bool) error {
	c := a.cfg
	switch {
	case miner:
		if c.XMRigTokenFile != "" {
			token, err := secret(c.XMRigTokenFile)
			if err != nil {
				return err
			}
			req.Header.Set("Authorization", "Bearer "+token)
		}
	case c.CookieFile != "":
		// Bitcoin Core replaces this cookie on each restart.
		cookie, err := secret(c.CookieFile)
		user, pass, ok := strings.Cut(cookie, ":")
		if err != nil || !ok || user == "" || pass == "" {
			return errUnavailable
		}
		req.SetBasicAuth(user, pass)
	case c.PasswordFile != "" && c.Coin != "XMR":
		pass, err := secret(c.PasswordFile)
		if err != nil {
			return err
		}
		req.SetBasicAuth(c.User, pass)
	}
	return nil
}

// Numeric counters can exceed JavaScript's integer precision. Preserve the
// input lexeme until we have converted the relevant field into its final type.
func decode(b []byte) (obj, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var result obj
	if d.Decode(&result) != nil || result == nil || d.Decode(new(any)) != io.EOF {
		return nil, errUnavailable
	}
	return result, nil
}
func (a *Adapter) request(ctx context.Context, endpoint string, body obj) (obj, error) {
	method := http.MethodPost
	var payload []byte
	if body == nil {
		method = http.MethodGet
	} else {
		payload, _ = json.Marshal(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, errUnavailable
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if err := a.authorize(req, body == nil); err != nil {
		return nil, err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, errOffline
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errUnavailable
	}
	const maxSize = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
	if err != nil || len(raw) > maxSize {
		return nil, errUnavailable
	}
	return decode(raw)
}

// Only the fixed methods in the per-coin adapters can reach this function.
func (a *Adapter) rpc(ctx context.Context, method string, params ...any) (any, error) {
	endpoint := a.cfg.URL
	if params == nil {
		params = []any{}
	}
	msg := obj{"method": method, "params": params}
	switch a.cfg.Coin {
	case "BTC":
		msg["id"], msg["jsonrpc"] = "orbit", "2.0"
	case "XMR":
		if strings.HasPrefix(method, "/") {
			r, err := a.request(ctx, endpoint+method, obj{})
			if err != nil {
				return nil, err
			}
			if r["status"] != "OK" {
				return nil, errUnavailable
			}
			return r, nil
		}
		endpoint += "/json_rpc"
		msg["id"], msg["jsonrpc"], msg["params"] = "orbit", "2.0", obj{}
		if len(params) > 0 {
			msg["params"] = params[0]
		}
	case "XRP":
		if len(params) == 0 {
			msg["params"] = []any{obj{}}
		}
	}
	envelope, err := a.request(ctx, endpoint, msg)
	if err != nil {
		return nil, err
	}
	result := envelope["result"]
	fields := object(result)
	if envelope["error"] != nil || result == nil || fields["error"] != nil || fields["status"] == "error" || (a.cfg.Coin == "XMR" && fields["status"] != nil && fields["status"] != "OK") {
		return nil, errUnavailable
	}
	return result, nil
}

func (a *Adapter) fields(ctx context.Context, method string, params ...any) obj {
	r, _ := a.rpc(ctx, method, params...)
	return object(r)
}
