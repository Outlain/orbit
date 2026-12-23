package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func checkSettings(t *testing.T, current, patch, want string) {
	t.Helper()
	data, err := mergeSettings([]byte(current), []byte(patch), false)
	if err != nil {
		t.Fatal(err)
	}
	var gotValues, wantValues map[string]any
	if err := json.Unmarshal(data, &gotValues); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wantValues); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValues, wantValues) {
		t.Errorf("got %s, want %s", data, want)
	}
}

func TestMergeSettingsAllControls(t *testing.T) {
	const settings = `{
		"projection":"map","mode":"single","color":"#da90F0","globe":"#BEEFFF",
		"spinSpeed":32,"spinMode":"continuous","spinDirection":"west","autoRotate":false,
		"dotSize":"fixed","dotSpeed":0.5,"pollMs":250,"markers":"boats","privateLines":"solid",
		"rate":0.3,"mining":false,"palette":{"BTC":"#123456","XMR":"#abcdef","XRP":"#FFFFFF"},
		"vpn":{
			"vpnMode":"separate","split":true,"preferred":1,"privateVia":"6","delay":120,"remember":false,
			"shared":"Tokyo","BTC":"São Paulo","XMR":"Miami","XRP":"Cape Town",
			"shared6":"","BTC6":"Singapore","XMR6":"Frankfurt","XRP6":"London",
			"sharedBackup":"Amsterdam","BTCBackup":"Toronto","XMRBackup":"Sydney","XRPBackup":""
		}
	}`
	checkSettings(t, "", settings, settings)
	checkSettings(t, settings, "{}", settings)
}

func TestMergeSettingsPartialUpdates(t *testing.T) {
	checkSettings(t, "", "{}", "{}")
	checkSettings(t, "", `{"autoRotate":false}`, `{"autoRotate":false}`)
	checkSettings(t,
		`{"palette":{"BTC":"#Fa4510","XRP":"#c88ede"},"vpn":{"BTC6":"Tokyo","split":true,"delay":60},"rate":2}`,
		`{"palette":{"BTC":"#000000"},"vpn":{"BTC6":"","split":false,"delay":0},"pollMs":100}`,
		`{"palette":{"BTC":"#000000","XRP":"#c88ede"},"vpn":{"BTC6":"","split":false,"delay":0},"rate":2,"pollMs":100}`)
}

func TestMergeSettingsRejectInvalidInput(t *testing.T) {
	for _, invalid := range []string{
		"", "null", "[]", "false", "{", "{} null", "{} trailing", `{"mining":true,}`,
		`{"mining":null}`, `{"autoRotate":"true"}`, `{"rate":0}`, `{"rate":1e999}`,
		`{"pollMs":1}`, `{"pollMs":"250"}`, `{"spinSpeed":2}`, `{"dotSpeed":32}`,
		`{"globe":"#123"}`, `{"color":"#ffffff\n"}`, `{"palette":{"BTC":"url()"}}`,
		`{"palette":null}`, `{"palette":[]}`, `{"palette":{"ETH":"#FFFFFF"}}`,
		`{"projection":"other"}`, `{"markers":"moon"}`, `{"privateLines":"dotted"}`,
		`{"vpn":{"BTC":""}}`, `{"vpn":{"shared":"<script>"}}`, `{"vpn":{"XRPBackup":"missing"}}`,
		`{"vpn":{"preferred":true}}`, `{"vpn":{"privateVia":4}}`, `{"vpn":{"delay":-10}}`,
		`{"vpn":{"unknown6":""}}`, `{"vpn":{"vpn":{}}}`, `{"vpn":{"split":{}}}`,
		`{"__proto__":{}}`, `{"vpn.split":true}`, `{"PollMs":250}`,
		`{"mode":"node","mode":"single"}`, `{"vpn":{"BTC":"Miami","\u0042TC":"Tokyo"}}`,
		`{"rate":1,"unknown":false}`,
	} {
		got, err := mergeSettings([]byte(`{"mining":true}`), []byte(invalid), false)
		if err == nil || got != nil {
			t.Errorf("invalid patch %q returned %s, %v", invalid, got, err)
		}
	}
	if _, err := mergeSettings([]byte(`{"rate":null}`), []byte(`{"rate":1}`), false); err == nil {
		t.Error("accepted invalid stored settings")
	}
}
