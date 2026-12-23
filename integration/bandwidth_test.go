package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// Both authenticated browser clients observe the same three agents concurrently.
// Include each client's initial full view, SSE framing and any periodic refreshes.
func measureFeeds(t *testing.T, client *http.Client, base, private string, prior *http.Response) {
	t.Helper()
	const duration = 12 * time.Second
	type result struct {
		frames, size, increments int
		valid                    bool
	}
	ready := make(chan struct{}, 2)
	ctx, cancel := context.WithTimeout(t.Context(), duration)
	defer cancel()
	measure := func(suffix string, done chan<- result) {
		var res result
		defer func() { done <- res }()
		req, err := http.NewRequestWithContext(ctx, "GET", base+"/api/live"+suffix, nil)
		if err != nil {
			return
		}
		response, err := client.Do(req)
		if err != nil {
			return
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return
		}
		ready <- struct{}{}
		scan := bufio.NewScanner(response.Body)
		scan.Buffer(make([]byte, 8192), 2<<20)
		for scan.Scan() {
			line := scan.Bytes()
			res.size += len(line) + 1
			if !bytes.HasPrefix(line, []byte("data: ")) {
				continue
			}
			var event struct {
				Nodes   []json.RawMessage
				Updates []json.RawMessage
			}
			if bytes.Contains(line, []byte(private)) || json.Unmarshal(line[6:], &event) != nil {
				return
			}
			if (res.frames == 0 || suffix == "") && len(event.Nodes) != 3 {
				return
			}
			res.frames++
			res.increments += len(event.Updates)
		}
		res.valid = ctx.Err() == context.DeadlineExceeded
	}
	legacy, compact := make(chan result, 1), make(chan result, 1)
	go measure("", legacy)
	go measure("?compact=1", compact)
	// Retire the setup stream only after both clients subscribe so the
	// sampling policy stays unchanged throughout the comparison.
	for range 2 {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal("comparison clients did not subscribe")
		}
	}
	prior.Body.Close()
	full, patch := <-legacy, <-compact
	if !full.valid || !patch.valid || full.frames < 30 || patch.frames < 30 || patch.increments < 30 {
		t.Fatalf("incomplete streams (full %+v, compact %+v)", full, patch)
	}
	t.Logf("3 agents, 128 peers each over %v. Full %.1f KiB/s (%d events), compact %.1f KiB/s (%d events, %d node updates), %.1f%% fewer bytes.",
		duration, float64(full.size)/duration.Seconds()/1024, full.frames,
		float64(patch.size)/duration.Seconds()/1024, patch.frames, patch.increments,
		100*(1-float64(patch.size)/float64(full.size)))
	if patch.size >= full.size {
		t.Fatal("no bandwidth savings")
	}
}
