package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestNodePreferences(t *testing.T) {
	dir := t.TempDir()
	s, key, d := testDashboard(t, dir)
	a, b := viewer(t, s, key), viewer(t, s, key)
	first, second := addTestNode(t, d), addTestNode(t, d) // Two Bitcoin registrations
	url := s.URL + "/api/live/settings"
	request(t, a, "PATCH", url, fmt.Sprintf(`{"groupBy":"custom","groups":{"%s":"North & West"},"hiddenNodes":{"%s":true},"nodeColors":{"%s":"#ABCDEF"}}`, first.ID, first.ID, first.ID), 200)
	request(t, b, "PATCH", url, fmt.Sprintf(`{"groups":{"%s":"South"},"nodeColors":{"%s":"#111222"}}`, second.ID, second.ID), 200)
	view := request(t, a, "GET", url, "", 200)
	for _, value := range []string{"North", "South", "#ABCDEF", "#111222", "true"} {
		if !strings.Contains(view, value) {
			t.Fatalf("missing %s", value)
		}
	}
	reset := fmt.Sprintf(`{"groups":{"%s":""},"hiddenNodes":{"%s":false},"nodeColors":{"%s":""}}`, first.ID, first.ID, first.ID)
	updated := request(t, b, "PATCH", url, reset, 200)
	if strings.Contains(updated, "North") || strings.Contains(updated, "#ABCDEF") || !strings.Contains(updated, "South") || !strings.Contains(updated, "false") {
		t.Fatal("reset crossed node boundaries")
	}
	if request(t, a, "PATCH", url, reset, 200) != updated {
		t.Fatal("redundant update changed revision")
	}
	// Arbitrary labels must remain text inside the JSON bootstrap element.
	request(t, b, "PATCH", url, fmt.Sprintf(`{"groups":{"%s":"</script><em>East</em>"}}`, first.ID), 200)
	if strings.Contains(request(t, b, "GET", s.URL+"/live", "", 200), "</script><em>East") {
		t.Fatal("raw markup in browser bootstrap")
	}
	if strings.Contains(request(t, b, "GET", s.URL+"/api/settings", "", 200), "groups") {
		t.Fatal("simulation inherited live settings")
	}
	expected := request(t, a, "GET", url, "", 200)
	s.CloseClientConnections()
	d.db.Close()
	next, _, _ := testDashboard(t, dir)
	if actual := request(t, viewer(t, next, key), "GET", next.URL+"/api/live/settings", "", 200); actual != expected {
		t.Fatal("preferences changed on restart")
	}
}

func TestNodePreferenceLimits(t *testing.T) {
	const simulation = `{"groupBy":"coin","hiddenNodes":{"XMR":true},"nodeColors":{"BTC":"#123456"},"groups":{"XRP":"Sydney"}}`
	checkSettings(t, "", simulation, simulation)
	if _, err := mergeSettings(nil, []byte(simulation), true); err == nil {
		t.Fatal("simulation keys in live profile")
	}
	for _, bad := range []string{
		`{"groupBy":"city"}`, `{"groups":{"__proto__":"bad"}}`, `{"groups":{"BTC":"bad\nname"}}`,
		`{"groups":{"XMR":"hidden\u202edirection"}}`, `{"groups":{"BTC":"a","BTC":"b"}}`,
		`{"groups":{"BTC":null}}`, `{"groups":{"XMR":[]}}`, `{"hiddenNodes":{"XRP":1}}`,
		`{"nodeColors":{"BTC":"red"}}`, `{"groups":{"BTC":"` + strings.Repeat("🌍", 21) + `"}}`,
		`{"groupBy":"custom","groups":{"BTC":"OK","ETH":"Oops"}}`,
	} {
		if _, err := mergeSettings(nil, []byte(bad), false); err == nil {
			t.Fatalf("unexpected success for %s", bad)
		}
	}
	labels, colors, hidden := M{}, M{}, M{}
	for i := range 256 {
		id := fmt.Sprintf("%024x", i)
		labels[id] = strings.Repeat("&", 40)
		colors[id] = "#abcdef"
		hidden[id] = true
	}
	patch, err := json.Marshal(M{"groups": labels, "nodeColors": colors, "hiddenNodes": hidden})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = mergeSettings(nil, patch, false); err == nil {
		t.Fatal("live identifiers in simulation")
	}
	s, key, _ := testDashboard(t, t.TempDir())
	c := viewer(t, s, key)
	api := s.URL + "/api/live/settings"
	before := request(t, c, "PATCH", api, string(patch), 200)
	extra := fmt.Sprintf(`{"groupBy":"location","groups":{"%024x":"Overflow"}}`, 256)
	request(t, c, "PATCH", api, extra, 400)
	if request(t, c, "GET", api, "", 200) != before {
		t.Fatal("invalid update partially applied")
	}
	next, err := mergeSettings(patch, []byte("{}"), true)
	if err != nil || !bytes.Equal(next, patch) {
		t.Fatal("full roster failed to round-trip")
	}
}
