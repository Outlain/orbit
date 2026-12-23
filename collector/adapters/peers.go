package adapters

import (
	"context"
	"crypto/rand"
	"net/netip"
	"strconv"
	"strings"
)

// PublicIP conservatively filters non-routable, local and special-use ranges.
// No host name received from a node is sent to a resolver.
func PublicIP(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" || !addr.IsGlobalUnicast() || addr.IsPrivate() {
		return false
	}
	if addr = addr.Unmap(); addr.Is4() {
		p := addr.As4()
		switch p[0] {
		case 0, 127:
			return false
		case 100:
			return p[1] < 64 || p[1] > 127
		case 169:
			return p[1] != 254
		case 192:
			return !(p[1] == 0 && (p[2] == 0 || p[2] == 2) || p[1] == 88 && p[2] == 99)
		case 198:
			return p[1] != 18 && p[1] != 19 && !(p[1] == 51 && p[2] == 100)
		case 203:
			return p[1] != 0 || p[2] != 113
		}
		return p[0] < 224 && !addr.IsPrivate()
	}
	p := addr.As16()
	if p[0]&0xe0 != 0x20 {
		return false
	}
	if p[0] == 0x20 && (p[1] == 2 || p[1] == 1 && (p[2] < 2 || p[2] == 13 && p[3] == 184)) {
		return false
	}
	return !(p[0] == 0x3f && p[1] == 0xff && p[2] < 16)
}

type connection struct {
	alias       string
	rx, tx, age any
}

func decreased(before, after any) bool {
	x, err1 := strconv.ParseUint(num(before), 10, 64)
	y, err2 := strconv.ParseUint(num(after), 10, 64)
	return err1 == nil && err2 == nil && x > y
}

func (a *Adapter) readPeers(ctx context.Context) (obj, error) {
	methods := map[string]string{"BTC": "getpeerinfo", "XMR": "get_connections", "XRP": "peers"}
	r, err := a.rpc(ctx, methods[a.cfg.Coin])
	if err != nil {
		return nil, err
	}
	switch a.cfg.Coin {
	case "XMR":
		// monerod omits the connections field when the list is empty.
		result := object(r)
		var present bool
		r, present = result["connections"]
		if !present && result["status"] == "OK" {
			r = []any{}
		}
	case "XRP":
		// xrpld returns a successful null list when there are no peers.
		result := object(r)
		var present bool
		r, present = result["peers"]
		if present && r == nil && result["status"] == "success" {
			r = []any{}
		}
	}
	list, ok := r.([]any)
	if !ok {
		return nil, errUnavailable
	}
	next := make(map[string]connection)
	items := make([]any, 0, min(len(list), 1024))
	for _, item := range list {
		if len(items) >= 1024 {
			break
		}
		p := object(item)
		if p == nil {
			continue
		}
		peer, key := a.normalizePeer(p)
		if key == "" {
			continue
		}
		if _, dup := next[key]; dup {
			continue
		}
		old := a.previous[key]
		c := connection{alias: old.alias, rx: peer["rx_bytes"], tx: peer["tx_bytes"], age: peer["age_s"]}
		if c.alias == "" || decreased(old.rx, c.rx) || decreased(old.tx, c.tx) || decreased(old.age, c.age) {
			c.alias = rand.Text()
		}
		next[key] = c
		peer["id"] = c.alias
		items = append(items, peer)
	}
	a.previous = next
	detail := "complete"
	if len(list) != len(items) {
		detail = "partial"
	}
	return obj{"detail": detail, "items": items, "total": int64(len(list))}, nil
}

func (a *Adapter) normalizePeer(p obj) (obj, string) {
	var key, endpoint, network string
	var rx, tx, inbound, latency, seconds any
	switch a.cfg.Coin {
	case "BTC":
		endpoint, network = str(p["addr"]), str(p["network"])
		if id := num(p["id"]); id != "" {
			key = id + ":" + num(p["conntime"])
		}
		inbound = p["inbound"]
		rx, tx, seconds = p["bytesrecv"], p["bytessent"], age(p["conntime"])
		if v, ok := decimal(p["pingtime"]).(float64); ok && v < 1e12 {
			latency = v * 1000
		}
	case "XMR":
		endpoint = str(p["address"])
		if endpoint == "" {
			endpoint = str(p["ip"])
		}
		key = str(p["connection_id"])
		// Monero's address type enum differs from its network zone enum.
		network = map[string]string{"1": "ipv4", "2": "ipv6", "3": "i2p", "4": "tor"}[num(p["address_type"])]
		inbound = p["incoming"]
		rx, tx, seconds = p["recv_count"], p["send_count"], integer(p["live_time"])
	case "XRP":
		endpoint = str(p["address"])
		key = str(p["public_key"])
		if key != "" {
			key += ":" + endpoint
		}
		inbound = p["inbound"]
		metrics := object(p["metrics"])
		rx, tx = metrics["total_bytes_recv"], metrics["total_bytes_sent"]
		seconds, latency = integer(p["uptime"]), decimal(p["latency"])
	}
	if key == "" {
		key = endpoint
	}
	direction := "unknown"
	if inbound == true {
		direction = "inbound"
	} else if inbound == false {
		direction = "outbound"
	}
	kind, ip := classify(network, endpoint)
	return obj{"network": kind, "ip": ip, "direction": direction, "rx_bytes": bytesCount(rx), "tx_bytes": bytesCount(tx), "age_s": seconds, "latency_ms": latency}, key
}

func classify(network, endpoint string) (string, any) {
	switch network {
	case "tor", "onion":
		return "tor", nil
	case "i2p":
		return "i2p", nil
	case "", "ipv4", "ipv6":
	default:
		return "other", nil
	}
	host, _, _ := strings.Cut(strings.ToLower(endpoint), ":")
	if strings.HasSuffix(host, ".onion") {
		return "tor", nil
	}
	if strings.HasSuffix(host, ".i2p") {
		return "i2p", nil
	}
	ip, _ := netip.ParseAddr(strings.Trim(endpoint, "[]"))
	if pair, err := netip.ParseAddrPort(endpoint); err == nil {
		ip = pair.Addr()
	}
	if !ip.IsValid() {
		if network == "" {
			network = "unknown"
		}
		return network, nil
	}
	ip = ip.Unmap()
	kind := "ipv6"
	if ip.Is4() {
		kind = "ipv4"
	}
	if !PublicIP(ip) {
		return kind, nil
	}
	return kind, ip.String()
}
