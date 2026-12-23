package adapters

import (
	"context"
	"os"
	"time"
)

func (a *Adapter) monero(ctx context.Context) *summary {
	info := a.fields(ctx, "get_info")
	length, ok := integer(info["height"]).(int64)
	if !ok {
		return nil
	}
	s := &summary{name: "monerod", version: text(info["version"]), uptime: age(info["start_time"]), network: "unknown", chain: chain("database")}
	if text(info["nettype"]) != nil {
		s.network = str(info["nettype"])
	}
	if in, ok := integer(info["incoming_connections_count"]).(int64); ok {
		if out, ok := integer(info["outgoing_connections_count"]).(int64); ok && out+in >= 0 {
			s.total = in + out
		}
	}
	if length > 0 {
		s.chain["height"], s.chain["tip_hash"] = length-1, hash(info["top_block_hash"])
	}
	s.chain["storage_bytes"] = bytesCount(info["database_size"])
	if info["untrusted"] == true {
		s.issue("bootstrap_node")
	}
	s.metrics = obj{"chain_length": length, "target_length": nil, "busy_syncing": truth(info["busy_syncing"]), "pool_txs": integer(info["tx_pool_size"]), "untrusted": truth(info["untrusted"])}
	if target, ok := integer(info["target_height"]).(int64); ok && target > 0 {
		s.metrics["target_length"] = target
		s.chain["progress"] = min(float64(length)/float64(target), 1)
	}
	switch info["synchronized"] {
	case true:
		s.chain["state"] = "synced"
		s.chain["progress"] = 1
	case false:
		s.chain["state"] = "syncing"
	}
	net := a.fields(ctx, "/get_net_stats")
	s.rx, s.tx = bytesCount(net["total_bytes_in"]), bytesCount(net["total_bytes_out"])
	if s.rx == nil || s.tx == nil {
		s.issue("totals_unavailable")
	}
	a.history(ctx, s)
	a.mining(ctx, s)
	return s
}

func (a *Adapter) mining(ctx context.Context, s *summary) {
	m := obj{"xmrig": nil, "p2pool": nil, "builtin": nil}
	if b := a.fields(ctx, "/mining_status"); b != nil && b["active"] != nil {
		m["builtin"] = obj{"active": truth(b["active"]), "hashrate_hs": decimal(b["speed"]), "threads": integer(b["threads_count"])}
	}
	if a.cfg.XMRigURL != "" {
		r, err := a.request(ctx, a.cfg.XMRigURL+"/2/summary", nil)
		if err != nil || r["hashrate"] == nil {
			s.issue("xmrig_unavailable")
		} else {
			m["xmrig"] = xmrig(r)
		}
	}
	if path := a.cfg.P2PoolFile; path != "" {
		if p := p2pool(path); p != nil {
			m["p2pool"] = p
			if p["state"] == "stale" {
				s.issue("p2pool_stale")
			}
		} else {
			s.issue("p2pool_unavailable")
		}
	}
	if m["xmrig"] != nil || m["builtin"] != nil || m["p2pool"] != nil {
		s.mining = m
	}
}

func xmrig(r obj) obj {
	rates, _ := object(r["hashrate"])["total"].([]any)
	rate := func(i int) any {
		if i >= len(rates) {
			return nil
		}
		return decimal(rates[i])
	}
	state := "unknown"
	if r["paused"] == true {
		state = "paused"
	} else if n, ok := rate(0).(float64); ok {
		if n > 0 {
			state = "active"
		} else {
			state = "inactive"
		}
	}
	c := object(r["connection"])
	accepted, rejected := integer(c["accepted"]), integer(c["rejected"])
	if accepted == nil {
		results := object(r["results"])
		accepted = integer(results["shares_good"])
		if good, ok := accepted.(int64); ok {
			if total, ok := integer(results["shares_total"]).(int64); ok && total >= good {
				rejected = total - good
			}
		}
	}
	// Pool host names and wallet identifiers never leave the collector.
	mode := "unknown"
	switch r["mode"] {
	case "solo", "p2pool", "pool":
		mode = str(r["mode"])
	}
	return obj{"state": state, "mode": mode, "version": text(r["version"]), "uptime_s": integer(r["uptime"]),
		"hashrate_10s": rate(0), "hashrate_60s": rate(1), "hashrate_15m": rate(2), "accepted": accepted, "rejected": rejected}
}

func p2pool(path string) obj {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	b, err := readLocal(path, 1<<20)
	if err != nil {
		return nil
	}
	r, err := decode(b)
	if err != nil || r["hashrate_15m"] == nil && r["connections"] == nil {
		return nil
	}
	state := "unknown"
	miners := integer(r["connections"])
	if n, ok := miners.(int64); ok {
		if n > 0 {
			state = "active"
		} else {
			state = "inactive"
		}
	}
	if delta := time.Since(info.ModTime()); delta > 2*time.Minute || delta < -time.Minute {
		state = "stale"
	}
	return obj{"sampled_at": info.ModTime().UTC().Format(time.RFC3339), "state": state, "miners": miners,
		"hashrate_15m": decimal(r["hashrate_15m"]), "hashrate_1h": decimal(r["hashrate_1h"]), "hashrate_24h": decimal(r["hashrate_24h"]),
		"shares_found": integer(r["shares_found"]), "shares_failed": integer(r["shares_failed"])}
}
