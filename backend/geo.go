package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/oschwald/maxminddb-golang/v2"
	"io/fs"
	"maps"
	"net/netip"
	"strings"
)

type locator struct {
	reader  *maxminddb.Reader
	centers map[string][2]float64
}

func openLocator(frontend fs.FS, path string) (*locator, error) {
	g := &locator{}
	if path == "" {
		return g, nil
	}
	script, err := fs.ReadFile(frontend, "countries.js")
	if err != nil {
		return nil, err
	}
	_, centers, ok := bytes.Cut(script, []byte("const countryCenters="))
	if !ok || json.Unmarshal(bytes.TrimSuffix(bytes.TrimSpace(centers), []byte(";")), &g.centers) != nil {
		return nil, errors.New("invalid country markers")
	}
	g.reader, err = maxminddb.Open(path)
	if err != nil {
		return nil, errors.New("cannot open local geolocation database")
	}
	return g, nil
}

type record struct {
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
	Country struct {
		Code string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
	Location struct {
		Latitude  *float64 `maxminddb:"latitude"`
		Longitude *float64 `maxminddb:"longitude"`
	} `maxminddb:"location"`
}

func (g *locator) place(rec record) M {
	code := strings.ToUpper(rec.Country.Code)
	if xy, ok := g.centers[code]; ok {
		city, lat, lon := rec.City.Names["en"], rec.Location.Latitude, rec.Location.Longitude
		if city != "" && lat != nil && lon != nil && *lat >= -90 && *lat <= 90 && *lon >= -180 && *lon <= 180 {
			return M{"country": code, "city": city, "lat": *lat, "lon": *lon, "precision": "city"}
		}
		return M{"country": code, "city": "", "lat": xy[1], "lon": xy[0], "precision": "country"}
	}
	return nil
}
func (g *locator) sanitize(input M, network string) M {
	result := maps.Clone(input)
	result["ip"] = nil
	if g.reader == nil || (network != "ipv4" && network != "ipv6") {
		return result
	}
	ip, err := netip.ParseAddr(textOf(input["ip"]))
	if err != nil || ip.Is4In6() || ip.Is4() != (network == "ipv4") || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return result
	}
	if ip.Is4() {
		b := ip.As4()
		if b[0] == 100 && b[1] >= 64 && b[1] <= 127 {
			return result
		}
	}
	var rec record
	row := g.reader.Lookup(ip)
	if row.Found() && row.Decode(&rec) == nil {
		if location := g.place(rec); location != nil {
			result["location"] = location
		}
	}
	return result
}
func (g *locator) clean(raw M) M {
	safe := maps.Clone(raw)
	origins := M{}
	for _, network := range []string{"ipv4", "ipv6"} {
		origins[network] = g.sanitize(object(object(raw["origin"])[network]), network)
	}
	safe["origin"] = origins
	peers := maps.Clone(object(raw["peers"]))
	if list, ok := peers["items"].([]any); ok {
		items := make([]any, 0, len(list))
		for _, item := range list {
			peer := object(item)
			items = append(items, g.sanitize(peer, textOf(peer["network"])))
		}
		peers["items"] = items
	}
	safe["peers"] = peers
	return safe
}
