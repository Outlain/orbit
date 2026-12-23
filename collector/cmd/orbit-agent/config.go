package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Outlain/orbit/collector/adapters"
)

type config struct {
	Dashboard string          `json:"dashboard"`
	Node      adapters.Config `json:"node"`
	IPv4      string          `json:"origin_ipv4"`
	IPv6      string          `json:"origin_ipv6"`
}

func validateHTTPS(raw string, hostOnly bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return false
	}
	return !hostOnly || raw == "https://"+u.Host
}
func (c *config) validate() error {
	c.Dashboard = strings.TrimSuffix(c.Dashboard, "/")
	if !validateHTTPS(c.Dashboard, true) {
		return errors.New("expected HTTPS collector address without a path")
	}
	for _, input := range []string{c.IPv4, c.IPv6} {
		if input != "" && !filepath.IsAbs(input) && !validateHTTPS(input, false) {
			return errors.New("origin source must be an absolute file path or plain HTTPS URL")
		}
	}
	for _, s := range []string{c.Node.CookieFile, c.Node.PasswordFile, c.Node.XMRigTokenFile, c.Node.P2PoolFile, c.Node.DataDir} {
		if s != "" && !filepath.IsAbs(s) {
			return errors.New("local data and credential paths must be absolute")
		}
	}
	if _, err := adapters.New(c.Node); err != nil {
		return errors.New("invalid local RPC settings")
	}
	return nil
}
func loadConfig(path string) (config, error) {
	var c config
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, errors.New("cannot read configuration")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		return c, errors.New("invalid configuration JSON or unknown field")
	}
	return c, c.validate()
}

func detectedCoin(proc string) string {
	supported := map[string]string{"bitcoind": "BTC", "bitcoin-qt": "BTC", "monerod": "XMR", "xrpld": "XRP", "rippled": "XRP"}
	files, _ := filepath.Glob(filepath.Join(proc, "[0-9]*", "comm"))
	var selected string
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		coin := supported[strings.TrimSpace(string(data))]
		if coin == "" {
			continue
		}
		if selected != "" && selected != coin {
			return ""
		}
		selected = coin
	}
	return selected
}

// The wizard asks for file paths only. Local credentials and pairing codes
// never become part of the JSON configuration.
func configure(in io.Reader, out, prompts io.Writer, detected string) error {
	scanner := bufio.NewScanner(in)
	var inputErr error
	ask := func(label, def string) string {
		if inputErr != nil {
			return ""
		}
		fmt.Fprint(prompts, label)
		if def != "" {
			fmt.Fprintf(prompts, " [%s]", def)
		}
		fmt.Fprint(prompts, " > ")
		if !scanner.Scan() {
			inputErr = errors.New("configuration interrupted")
			return ""
		}
		answer := strings.TrimSpace(scanner.Text())
		if answer == "" {
			return def
		}
		return answer
	}
	var c config
	if detected != "" {
		fmt.Fprintln(prompts, "Detected", detected, "on this machine. Press Enter to confirm or choose another.")
	}
	choice := strings.ToUpper(ask("1 Bitcoin Core   2 Monero   3 XRP Ledger", detected))
	switch choice {
	case "1", "BTC":
		c.Node.Coin = "BTC"
	case "2", "XMR":
		c.Node.Coin = "XMR"
	case "3", "XRP":
		c.Node.Coin = "XRP"
	default:
		return errors.New("choose 1, 2 or 3")
	}
	c.Dashboard = ask("Orbit collector address", "https://orbit.home.arpa:8444")
	port := map[string]string{"BTC": "8332", "XMR": "18081", "XRP": "5005"}[c.Node.Coin]
	c.Node.URL = ask("Local node RPC URL", "http://localhost:"+port)
	if c.Node.Coin == "BTC" {
		c.Node.CookieFile = ask("Absolute cookie path or Enter for username and password file", "")
	}
	if c.Node.CookieFile == "" {
		c.Node.User = ask("Local RPC username or Enter for none", "")
		if c.Node.User != "" {
			c.Node.PasswordFile = ask("Absolute RPC password file path", "")
		}
	}
	if c.Node.Coin == "XMR" {
		c.Node.XMRigURL = ask("Optional local XMRig API URL", "")
		if c.Node.XMRigURL != "" {
			c.Node.XMRigTokenFile = ask("Optional XMRig token file path", "")
		}
		c.Node.P2PoolFile = ask("Optional P2Pool stratum file path", "")
	}
	if c.Node.Coin == "XRP" {
		c.Node.DataDir = ask("Optional dedicated XRP ledger data directory", "")
	}
	if inputErr != nil {
		return inputErr
	}
	if err := c.validate(); err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(c)
}
