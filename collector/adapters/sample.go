package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// obj is an alias so the resulting JSON documents also interoperate with
// code that reads map[string]any directly.
type obj = map[string]any

func object(v any) obj { r, _ := v.(obj); return r }
func str(v any) string { s, _ := v.(string); return s }
func text(v any) any {
	s := str(v)
	if s == "" || len(s) > 128 || strings.ContainsAny(s, "\x00\n\r<>") {
		return nil
	}
	return s
}
func truth(v any) any {
	if b, ok := v.(bool); ok {
		return b
	}
	return nil
}
func num(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case int64, int, uint64:
		return fmt.Sprint(x)
	}
	return ""
}
func integer(v any) any {
	n, err := strconv.ParseInt(num(v), 10, 64)
	if err != nil || n < 0 {
		return nil
	}
	return n
}
func decimal(v any) any {
	n, err := strconv.ParseFloat(num(v), 64)
	if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return nil
	}
	return n
}
func bytesCount(v any) any {
	n, err := strconv.ParseUint(num(v), 10, 64)
	if err != nil {
		return nil
	}
	return strconv.FormatUint(n, 10)
}
func utc(v any, offset int64) any {
	if n, ok := integer(v).(int64); ok && n <= 253402300799-offset {
		return time.Unix(n+offset, 0).UTC().Format(time.RFC3339)
	}
	return nil
}
func age(v any) any {
	if n, ok := integer(v).(int64); ok && n > 0 {
		return max(int64(0), time.Now().Unix()-n)
	}
	return nil
}

var hashRE = regexp.MustCompile("^[A-Fa-f0-9]{64}$")

func hash(v any) any {
	if hashRE.MatchString(str(v)) {
		return str(v)
	}
	return nil
}
func chain(scope string) obj {
	return obj{"state": "unknown", "height": nil, "tip_hash": nil, "tip_time": nil, "progress": nil, "storage_bytes": nil, "storage_scope": scope}
}

type Adapter struct {
	cfg                             Config
	client                          *http.Client
	session                         string
	previous                        map[string]connection
	meta                            *summary
	refresh, peerRetry, timeStorage time.Time
	storage                         any
	scan                            chan any
}
type summary struct {
	name, network                          string
	version, uptime, rx, tx, total, mining any
	chain, metrics                         obj
	recent                                 []obj
	issues                                 []string
}

func (s *summary) issue(code string) {
	for _, existing := range s.issues {
		if existing == code {
			return
		}
	}
	s.issues = append(s.issues, code)
}

// Sample returns a fresh snapshot. Failure to contact the daemon is an error.
// Missing optional methods only remove the unavailable data.
func (a *Adapter) Sample(ctx context.Context, nodeID, sessionID string) (map[string]any, error) {
	if a.session != sessionID {
		a.session = sessionID
		a.previous = nil
		a.meta = nil
		a.peerRetry = time.Time{}
	}
	now := time.Now()
	var peers obj
	if !now.Before(a.peerRetry) {
		var err error
		peers, err = a.readPeers(ctx)
		if err != nil {
			a.previous = nil
			if err == errOffline {
				a.meta = nil
				return nil, err
			}
			// Do not repeatedly call a restricted method on the fast path.
			a.peerRetry = now.Add(5 * time.Second)
			a.refresh = time.Time{}
		}
	}
	if a.meta == nil || !now.Before(a.refresh) {
		var s *summary
		switch a.cfg.Coin {
		case "BTC":
			s = a.bitcoin(ctx)
		case "XMR":
			s = a.monero(ctx)
		case "XRP":
			s = a.xrpl(ctx)
		}
		if s == nil || ctx.Err() != nil {
			a.previous = nil
			a.meta = nil
			a.peerRetry = time.Time{}
			return nil, errUnavailable
		}
		a.meta = s
		a.refresh = time.Now().Add(5 * time.Second)
	}
	s := a.meta
	issues := append([]string{}, s.issues...)
	if peers == nil {
		peers = obj{"detail": "unavailable", "total": s.total, "items": nil}
		issues = append(issues, "peers_unavailable")
	} else if peers["detail"] == "partial" {
		issues = append(issues, "peers_partial")
	}
	status := "ok"
	if len(issues) > 0 {
		status = "partial"
	}
	origin := func() obj { return obj{"status": "disabled", "ip": nil, "checked_at": nil} }
	return obj{
		"schema_version": "1.0", "coin": a.cfg.Coin, "node_id": nodeID, "session_id": sessionID,
		"sampled_at": now.UTC().Format(time.RFC3339Nano), "network": s.network,
		"app":    obj{"name": s.name, "version": s.version, "uptime_s": s.uptime, "rpc_status": status},
		"origin": obj{"ipv4": origin(), "ipv6": origin()},
		"peers":  peers, "traffic": obj{"rx_bytes": s.rx, "tx_bytes": s.tx},
		"chain": s.chain, "recent": s.recent, "metrics": s.metrics, "mining": s.mining, "issues": issues,
	}, nil
}
