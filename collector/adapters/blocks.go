package adapters

import (
	"context"
	"strings"
)

// Follow parent links from this sample's tip. A cache entry is reusable only
// when its hash and height both agree, even on a same-height reorganization.
func (a *Adapter) history(ctx context.Context, s *summary) {
	height, ok := s.chain["height"].(int64)
	tip := str(s.chain["tip_hash"])
	if !ok || tip == "" {
		return
	}
	known := map[string]obj{}
	if a.meta != nil {
		for _, row := range a.meta.recent {
			known[strings.ToLower(str(row["hash"]))] = row
		}
	}
	var headers map[string]obj
	for len(s.recent) < 12 && height >= 0 && tip != "" {
		row := known[strings.ToLower(tip)]
		if row == nil {
			switch a.cfg.Coin {
			case "BTC":
				row = a.bitcoinBlock(ctx, tip)
			case "XRP":
				row = a.ledger(ctx, tip)
			case "XMR":
				if headers == nil {
					headers = a.headers(ctx, height)
				}
				row = headers[strings.ToLower(tip)]
			}
		}
		if row == nil || row["height"] != height || !strings.EqualFold(str(row["hash"]), tip) {
			s.issue("history_partial")
			break
		}
		if len(s.recent) == 0 {
			s.chain["tip_time"] = row["time"]
		}
		s.recent = append(s.recent, row)
		// XRP Ledger sequences start at one, unlike Bitcoin and Monero heights.
		if a.cfg.Coin == "XRP" && height == 1 {
			break
		}
		tip = str(row["parent_hash"])
		height--
	}
}

func (a *Adapter) bitcoinBlock(ctx context.Context, tip string) obj {
	b := a.fields(ctx, "getblock", tip, 1)
	if b == nil {
		return nil
	}
	return obj{"hash": hash(b["hash"]), "height": integer(b["height"]), "parent_hash": hash(b["previousblockhash"]),
		"time": utc(b["time"], 0), "tx_count": integer(b["nTx"]), "size_bytes": integer(b["size"]), "weight_units": integer(b["weight"]), "weight_bytes": nil}
}
func (a *Adapter) headers(ctx context.Context, height int64) map[string]obj {
	r := a.fields(ctx, "get_block_headers_range", obj{"start_height": max(0, height-11), "end_height": height})
	rows, _ := r["headers"].([]any)
	data := map[string]obj{}
	for _, v := range rows {
		b := object(v)
		if b["orphan_status"] == true || hash(b["hash"]) == nil {
			continue
		}
		data[strings.ToLower(str(b["hash"]))] = obj{
			"hash": b["hash"], "height": integer(b["height"]), "parent_hash": hash(b["prev_hash"]), "time": utc(b["timestamp"], 0),
			"tx_count": integer(b["num_txes"]), "size_bytes": nil, "weight_units": nil, "weight_bytes": integer(b["block_weight"]),
		}
	}
	return data
}
func (a *Adapter) ledger(ctx context.Context, tip string) obj {
	r := a.fields(ctx, "ledger", obj{"ledger_hash": tip, "transactions": true, "expand": false})
	if r["validated"] != true {
		return nil
	}
	b := object(r["ledger"])
	var txCount any
	if txs, ok := b["transactions"].([]any); ok {
		txCount = len(txs)
	}
	id := hash(b["ledger_hash"])
	if id == nil {
		id = hash(r["ledger_hash"])
	}
	return obj{"hash": id, "height": integer(b["ledger_index"]), "parent_hash": hash(b["parent_hash"]), "time": utc(b["close_time"], 946684800),
		"tx_count": txCount, "size_bytes": nil, "weight_units": nil, "weight_bytes": nil}
}
