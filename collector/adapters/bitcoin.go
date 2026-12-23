package adapters

import (
	"context"
	"fmt"
)

func (a *Adapter) bitcoin(ctx context.Context) *summary {
	info := a.fields(ctx, "getblockchaininfo")
	height := integer(info["blocks"])
	if height == nil {
		return nil
	}
	s := &summary{name: "Bitcoin Core", network: "unknown", chain: chain("blocks_undo")}
	if text(info["chain"]) != nil {
		s.network = str(info["chain"])
	}
	network := a.fields(ctx, "getnetworkinfo")
	if network == nil {
		s.issue("network_info_unavailable")
	}
	// Numeric versions avoid relaying customized user-agent comments.
	if n, ok := integer(network["version"]).(int64); ok {
		s.version = fmt.Sprintf("%d.%d.%d", n/10000, n/100%100, n%100)
	}
	s.total = integer(network["connections"])
	up, _ := a.rpc(ctx, "uptime")
	s.uptime = integer(up)
	net := a.fields(ctx, "getnettotals")
	s.rx, s.tx = bytesCount(net["totalbytesrecv"]), bytesCount(net["totalbytessent"])
	if s.rx == nil || s.tx == nil {
		s.issue("totals_unavailable")
	}
	s.chain["height"], s.chain["tip_hash"] = height, hash(info["bestblockhash"])
	s.chain["storage_bytes"], s.chain["tip_time"] = bytesCount(info["size_on_disk"]), utc(info["time"], 0)
	if p, ok := decimal(info["verificationprogress"]).(float64); ok && p <= 1 {
		s.chain["progress"] = p
	}
	switch info["initialblockdownload"] {
	case true:
		s.chain["state"] = "syncing"
	case false:
		s.chain["state"] = "synced"
	}
	pool := a.fields(ctx, "getmempoolinfo")
	if pool == nil {
		s.issue("mempool_unavailable")
	}
	fee := a.fields(ctx, "estimatesmartfee", 6)
	s.metrics = obj{
		"headers": integer(info["headers"]), "initial_download": truth(info["initialblockdownload"]), "pruned": truth(info["pruned"]), "prune_height": integer(info["pruneheight"]),
		"mempool_txs": integer(pool["size"]), "mempool_vbytes": integer(pool["bytes"]), "mempool_memory_bytes": integer(pool["usage"]),
		"fee_target_blocks": integer(fee["blocks"]), "fee_sat_vb": nil,
	}
	if n, ok := decimal(fee["feerate"]).(float64); ok && n < 1e12 {
		s.metrics["fee_sat_vb"] = n * 100000
	}
	a.history(ctx, s)
	return s
}
