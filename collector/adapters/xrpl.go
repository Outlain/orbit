package adapters

import (
	"context"
	"io/fs"
	"path/filepath"
	"strconv"
	"time"
)

func (a *Adapter) xrpl(ctx context.Context) *summary {
	info := object(a.fields(ctx, "server_info")["info"])
	if info == nil || info["server_state"] == nil && info["validated_ledger"] == nil {
		return nil
	}
	s := &summary{name: "xrpld", version: text(info["build_version"]), uptime: integer(info["uptime"]), network: "unknown", chain: chain("unknown"), total: integer(info["peers"])}
	if n, ok := integer(info["network_id"]).(int64); ok {
		if n == 0 {
			s.network = "mainnet"
		} else {
			s.network = "network-" + strconv.FormatInt(n, 10)
		}
	}
	// Closed ledgers can still be superseded. Only validated tips count.
	validated := object(info["validated_ledger"])
	s.chain["height"], s.chain["tip_hash"] = integer(validated["seq"]), hash(validated["hash"])
	if s.chain["height"] == nil {
		s.chain["state"] = "waiting"
	} else {
		switch info["server_state"] {
		case "full", "validating", "proposing":
			s.chain["state"] = "synced"
		case "connected", "syncing", "tracking":
			s.chain["state"] = "syncing"
		case "disconnected":
			s.chain["state"] = "waiting"
		}
	}
	closeInfo := object(info["last_close"])
	ranges := str(info["complete_ledgers"])
	s.metrics = obj{
		"server_state": text(info["server_state"]), "complete_ledgers": nil, "validated_age_s": integer(validated["age"]),
		"trusted_validators": nil, "quorum": integer(info["validation_quorum"]), "proposers": integer(closeInfo["proposers"]),
		"convergence_s": decimal(closeInfo["converge_time_s"]), "base_fee_xrp": nil,
	}
	if ranges != "" && len(ranges) <= 4096 {
		s.metrics["complete_ledgers"] = ranges
	}
	if n, ok := decimal(validated["base_fee_xrp"]).(float64); ok {
		s.metrics["base_fee_xrp"] = strconv.FormatFloat(n, 'f', -1, 64)
	}
	if keys, ok := a.fields(ctx, "validators")["trusted_validator_keys"].([]any); ok {
		s.metrics["trusted_validators"] = len(keys)
	} else {
		s.issue("validators_unavailable")
	}
	a.history(ctx, s)
	if a.cfg.DataDir != "" {
		a.storageSample(s)
	}
	return s
}

// Measure apparent file sizes only, on request. The read can block on network
// storage. Keep it off the collector loop and allow only one outstanding scan.
func (a *Adapter) storageSample(s *summary) {
	if a.scan != nil {
		select {
		case a.storage = <-a.scan:
			a.scan = nil
		default:
		}
	}
	if a.scan == nil && time.Now().After(a.timeStorage) {
		a.timeStorage = time.Now().Add(time.Hour)
		a.scan = make(chan any, 1)
		go func(dir string, done chan<- any) { done <- directoryBytes(dir) }(a.cfg.DataDir, a.scan)
	}
	s.chain["storage_scope"] = "data_dir"
	s.chain["storage_bytes"] = a.storage
	if a.storage == nil && a.scan == nil {
		s.issue("storage_unavailable")
	}
}
func directoryBytes(dir string) any {
	dir = filepath.Clean(dir)
	if !filepath.IsAbs(dir) || dir == string(filepath.Separator) {
		return nil
	}
	var size int64
	deadline := time.Now().Add(2 * time.Minute)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || time.Now().After(deadline) || path == dir && !d.IsDir() {
			return errUnavailable
		}
		if d.Type().IsRegular() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			size += info.Size()
		}
		return nil
	})
	if err != nil {
		return nil
	}
	return bytesCount(size)
}
