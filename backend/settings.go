package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
)

var errInvalidSettings = errors.New("invalid dashboard settings")

func settingChoice[T comparable](options ...T) func(any) bool {
	return func(value any) bool {
		v, ok := value.(T)
		return ok && slices.Contains(options, v)
	}
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func validColor(value any) bool {
	color, ok := value.(string)
	return ok && hexColor.MatchString(color)
}

var presetCity = settingChoice("Amsterdam", "Cape Town", "Frankfurt", "London", "Miami",
	"São Paulo", "Singapore", "Sydney", "Tokyo", "Toronto")

// Empty means "same as IPv4" for IPv6 and "unlocated" for a fallback.
func optionalCity(value any) bool {
	return value == "" || presetCity(value)
}

// Match the values stored by the frontend, including the internal spin rates
// behind its speed labels. JSON numbers decode as float64.
var settingRules = map[string]map[string]func(any) bool{
	"": {
		"projection":    settingChoice("globe", "map"),
		"mode":          settingChoice("node", "single"),
		"color":         validColor,
		"globe":         validColor,
		"autoRotate":    settingChoice(true, false),
		"spinSpeed":     settingChoice[float64](0.05, 0.25, 1, 4, 16, 32),
		"spinMode":      settingChoice("swing", "continuous"),
		"spinDirection": settingChoice("east", "west"),
		"dotSize":       settingChoice("volume", "fixed"),
		"dotSpeed":      settingChoice[float64](0.25, 0.5, 1, 2, 3, 4),
		"pollMs":        settingChoice[float64](100, 250, 500, 1000, 2000),
		"markers":       settingChoice("satellites", "islands", "boats"),
		"privateLines":  settingChoice("dashed", "solid"),
		"rate":          settingChoice[float64](0.3, 1, 2),
		"mining":        settingChoice(true, false),
	},
	"palette": {
		"BTC": validColor, "XMR": validColor, "XRP": validColor,
	},
	"vpn": {
		"vpnMode":      settingChoice("shared", "separate"),
		"split":        settingChoice(true, false),
		"preferred":    settingChoice[float64](0, 1),
		"privateVia":   settingChoice("auto", "4", "6"),
		"delay":        settingChoice[float64](0, 10, 30, 60, 120),
		"remember":     settingChoice(true, false),
		"shared":       presetCity,
		"BTC":          presetCity,
		"XMR":          presetCity,
		"XRP":          presetCity,
		"shared6":      optionalCity,
		"BTC6":         optionalCity,
		"XMR6":         optionalCity,
		"XRP6":         optionalCity,
		"sharedBackup": optionalCity,
		"BTCBackup":    optionalCity,
		"XMRBackup":    optionalCity,
		"XRPBackup":    optionalCity,
	},
}

// mergeSettings builds a fresh object so a rejected patch cannot change the
// stored state. Missing fields stay absent until a browser explicitly sets them.
func mergeSettings(current, patch []byte) ([]byte, error) {
	out := make(map[string]any)
	if len(current) == 0 {
		current = []byte("{}")
	}
	for _, data := range [][]byte{current, patch} {
		d := json.NewDecoder(bytes.NewReader(data))
		if !readSettings(d, out, "") {
			return nil, errInvalidSettings
		}
		if _, err := d.Token(); err != io.EOF {
			return nil, errInvalidSettings
		}
	}
	return json.Marshal(out)
}

// Read tokens to reject repeated names, even if a duplicate has different
// JSON escaping. Only the two known groups can contain nested objects.
func readSettings(d *json.Decoder, dst map[string]any, group string) bool {
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return false
	}
	seen := make(map[string]bool)
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		if err != nil || !ok || key == "" || seen[key] {
			return false
		}
		seen[key] = true
		if group == "" && (key == "palette" || key == "vpn") {
			nested, _ := dst[key].(map[string]any)
			if nested == nil {
				nested = make(map[string]any)
			}
			if !readSettings(d, nested, key) {
				return false
			}
			dst[key] = nested
			continue
		}
		valid := settingRules[group][key]
		value, err := d.Token()
		if err != nil || valid == nil || !valid(value) {
			return false
		}
		dst[key] = value
	}
	t, err := d.Token()
	return err == nil && t == json.Delim('}')
}
