package adapters

import (
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Optional real-process integration checks. Explicit absolute paths only.
// Each daemon has a disposable data folder, no peers and a loopback RPC port.
func TestOfflineDaemons(t *testing.T) {
	for name, env := range map[string]string{
		"BTC":        "ORBIT_TEST_BITCOIND",
		"XMR":        "ORBIT_TEST_MONEROD",
		"XMR_digest": "ORBIT_TEST_MONEROD",
		"XRP":        "ORBIT_TEST_XRPLD",
	} {
		t.Run(name, func(t *testing.T) {
			coin := name
			if name == "XMR_digest" {
				coin = "XMR"
			}
			bin := os.Getenv(env)
			if bin == "" {
				t.Skip("set " + env + " to test a verified offline binary")
			}
			if !filepath.IsAbs(bin) {
				t.Fatal("expected absolute binary path")
			}
			dir := t.TempDir()
			loopback := net.IPv4(127, 0, 0, 1).String()
			listener, err := net.Listen("tcp4", net.JoinHostPort(loopback, "0"))
			if err != nil {
				t.Fatal(err)
			}
			addr := listener.Addr().String()
			_, port, _ := net.SplitHostPort(addr)
			cfg := Config{Coin: coin, URL: "http://" + addr}
			var args []string
			switch coin {
			case "BTC":
				cfg.CookieFile = filepath.Join(dir, "regtest", ".cookie")
				args = []string{"-datadir=" + dir, "-regtest", "-disablewallet", "-listen=0", "-networkactive=0", "-dnsseed=0", "-fixedseeds=0", "-listenonion=0", "-rpcport=" + port, "-printtoconsole=0"}
			case "XMR":
				args = []string{"--data-dir", dir, "--regtest", "--offline", "--no-zmq", "--disable-dns-checkpoints", "--check-updates", "disabled", "--non-interactive", "--p2p-bind-ip", loopback, "--rpc-bind-ip", loopback, "--rpc-bind-port", port}
				if name == "XMR_digest" {
					// Keep the ephemeral test password off the command line.
					cfg.User = "orbit"
					cfg.PasswordFile = filepath.Join(dir, "rpc-password")
					file := filepath.Join(dir, "monerod.conf")
					value := rand.Text()
					if err := os.WriteFile(file, []byte("rpc-login="+cfg.User+":"+value+"\n"), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(cfg.PasswordFile, []byte(value+"\n"), 0600); err != nil {
						t.Fatal(err)
					}
					args = append(args, "--config-file", file)
				}
			case "XRP":
				conf := fmt.Sprintf("[server]\nlocal\n[local]\nport = %s\nip = %s\nadmin = %s\nprotocol = http\n[node_db]\ntype=Memory\npath=%s\n[database_path]\n%s\n", port, loopback, loopback, filepath.Join(dir, "memory"), dir)
				file := filepath.Join(dir, "isolated.cfg")
				if err := os.WriteFile(file, []byte(conf), 0600); err != nil {
					t.Fatal(err)
				}
				args = []string{"--standalone", "--start", "--conf", file}
			}
			cmd := exec.Command(bin, args...)
			cmd.Dir = dir
			cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "LC_ALL=C"}
			listener.Close()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait(); close(done) }()
			defer func() {
				cmd.Process.Signal(os.Interrupt)
				select {
				case <-done:
				case <-time.After(4 * time.Second):
					cmd.Process.Kill()
					<-done
				}
			}()
			a := fixture(t, cfg)
			deadline := time.Now().Add(20 * time.Second)
			for {
				select {
				case err := <-done:
					t.Fatalf("offline daemon stopped early (%v)", err)
				case <-time.After(200 * time.Millisecond):
				}
				if _, err := a.Sample(t.Context(), "test", "warmup"); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("timeout waiting for local daemon")
				}
			}
			if name == "XMR_digest" {
				unauthenticated := fixture(t, Config{Coin: coin, URL: cfg.URL})
				if _, err := unauthenticated.rpc(t.Context(), "get_info"); err == nil {
					t.Fatal("expected a password-protected test endpoint")
				}
			}
			d := read(t, a, "daemon")
			peers := object(d["peers"])
			if total, ok := peers["total"].(int64); !ok || total != 0 || peers["detail"] != "complete" {
				t.Fatal("expected an isolated node")
			}
			if len(d["recent"].([]obj)) == 0 || object(d["app"])["rpc_status"] != "ok" {
				t.Fatalf("incomplete response, issues %v", d["issues"])
			}
			t.Logf("version=%v, state=%v, height=%v, history=%d, peers=%s, issues=%v", object(d["app"])["version"], object(d["chain"])["state"], object(d["chain"])["height"], len(d["recent"].([]obj)), peers["detail"], d["issues"])
		})
	}
}
