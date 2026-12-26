# Connect your node VMs to Orbit v1.0.0-beta.3

Install the [dashboard](INSTALLATION.md) once. Run the steps below separately on each node VM. Orbit monitors existing applications. If you have not installed those applications yet, use the [Bitcoin Core](https://bitcoincore.org/en/download/), [Monero](https://docs.getmonero.org/running-node/monerod-systemd/) or [XRP Ledger](https://xrpl.org/docs/infrastructure/installation) instructions first.

| Machine | What to install | How it connects |
| --- | --- | --- |
| Dashboard | Orbit Docker image with persistent storage | Accepts browser HTTPS on 8443 and collector traffic on 8444 by default |
| Bitcoin VM | Bitcoin Core and one Orbit agent | Reads the local Bitcoin RPC interface |
| Monero VM | Monero daemon and one Orbit agent | Reads the daemon and, optionally, local XMRig and P2Pool |
| XRP Ledger VM | XRP Ledger server and one Orbit agent | Reads local JSON-RPC, optionally measures the data directory |
| Tor or I2P router | No Orbit software | The coin node reports its own supported connection types |
| Phone or desktop | Browser only | Sign in to the dashboard |

The **agent** is the Go collector. **RPC** means a program's built-in interface for requesting information. Each agent opens an outbound encrypted connection to Orbit. There is no inbound Orbit port on a node VM. No Go compiler, Docker socket, host packet capture or wallet seed is needed.

Install only the collectors you use. For example, a dashboard with Bitcoin and Monero needs no XRP service. Add another instance later with a fresh name and pairing code. Use distinct dashboard names such as **Bitcoin primary** and **Bitcoin standby** so they are easy to find. Each registration keeps its own history, appearance and polling override.

**Already paired on beta.1 or beta.2?** [Upgrade only the dashboard](INSTALLATION.md#upgrade-from-beta1-or-beta2). Leave your collectors running. For a fresh install use the beta.3 files together. To refresh existing binaries, follow the download instructions below and use the [installer's upgrade option](../install/README.md#installer-actions) with each original instance name. Skip configuration and pairing for those instances.

## 1. Prepare the network

1. On the dashboard machine check `docker compose ps` in the Compose directory. The collector listener must be reachable from the node VMs. Allow TCP 8444 from the node VMs to that machine on your private network. Keep the browser port limited to trusted clients. Avoid public port forwarding.
2. On each node VM check `getent hosts orbit.home.arpa` if you use that local DNS name. Otherwise use your actual dashboard name or address. The wizard needs the full collector URL such as `https://orbit.home.arpa:8444`. Using the browser port here will fail.
3. Check that the dashboard and node clocks agree. Time controls certificate validity and invitation expiry. Keep time synchronization enabled.
4. Confirm the node application's RPC endpoint is reachable on the VM's loopback interface. Loopback means connections stay on that machine. For a containerized node, arrange a local-only RPC endpoint reachable from the host. A container's own localhost belongs to the container. Never publish an unrestricted RPC interface across your network for this purpose.

## 2. Download the matching release on each node VM

These instructions target Debian-family Linux with systemd on AMD64 or ARM64. You need curl, standard GNU tools, a text editor such as nano and administrative access. In an existing root shell, omit the leading `sudo` on administrative commands. For the service-account check, use `runuser -u orbit-btc --` in place of `sudo -u orbit-btc`. Use a private, fresh directory. If the VM has no internet access, transfer the three files from a trusted download machine and verify them on the VM before running the installer.

```sh
umask 077
mkdir orbit-install-beta3
cd orbit-install-beta3
uname -m
```

Choose the architecture. A result of `x86_64` means AMD64, including Intel processors. A result of `aarch64` or `arm64` means ARM64.

```sh
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "Unsupported CPU architecture"; exit 1 ;;
esac
release=https://github.com/Outlain/orbit/releases/download/v1.0.0-beta.3
curl -fLSso install.sh "$release/install.sh"
curl -fLSso "orbit-agent-linux-$arch" "$release/orbit-agent-linux-$arch"
curl -fLSso SHA256SUMS "$release/SHA256SUMS"
sha256sum --strict --ignore-missing -c SHA256SUMS
```

Check for **OK** beside both `install.sh` and your agent binary. Stop on any failure. A checksum detects a changed download. It cannot independently verify a publisher when the files and checksum all come from the same location. Review [the installer source](../install/install.sh) before giving it administrator privileges. Keep the directory for future maintenance. Run the commands in your VM's section from this directory.

## 3. Choose the correct node VM

The installer reads local process names and suggests a coin when unambiguous. Confirm that selection or use **1** for Bitcoin, **2** for Monero or **3** for XRP Ledger. If running multiple instances on one machine, use a unique lowercase instance name and RPC port for each, and a fresh pairing code per instance.

### Bitcoin VM

Check the running node using its existing authorized account.

```sh
bitcoin-cli getblockcount
bitcoin-cli getconnectioncount
```

Use a dedicated local monitoring account with the smallest practical privileges. Bitcoin Core's [authentication and RPC restrictions](https://github.com/bitcoin/bitcoin/blob/master/doc/JSON-RPC-interface.md) are important because access to its full interface is powerful. If using a dedicated RPC account, prepare the credentials on the Bitcoin VM with Bitcoin Core's [rpcauth tool](https://github.com/bitcoin/bitcoin/blob/master/share/rpcauth/rpcauth.py). Keep the generated authorization line on the node. Apply changes using the node's normal configuration and restart process.

The adapter calls `getpeerinfo`, `getnetworkinfo`, `getnettotals`, `getblockchaininfo`, `getblock`, `uptime`, `getmempoolinfo` and `estimatesmartfee`. If you already administer RPC method allowlists, limit the dedicated monitoring user to these methods. Review the permissions of all other RPC users before enabling a new allowlist because Bitcoin Core's default behavior for unlisted users can change.

```sh
sudo sh install.sh btc
```

1. Choose **1** and enter the collector URL. The common Bitcoin mainnet URL for local RPC is `http://localhost:8332`. Use the actual configured port.
2. For an existing readable Bitcoin authentication cookie, supply its absolute path. Orbit re-reads this rotating file. Only use this option if the service account can safely access the cookie and you accept its privileges. Avoid copying it, making it public or granting access to the whole node directory.
3. For a dedicated username and password file, leave the cookie prompt blank, enter the monitoring username and specify `/etc/orbit/btc/rpc.password`. Enter a file path at the prompt. Never type the password there.
4. If the password file does not exist yet, the local access check will stop. The installer will already have created the service account and configuration directory. Create the file below with the generated password alone on one line. The authorization line belongs in the node's configuration.

```sh
sudo nano /etc/orbit/btc/rpc.password
sudo chmod 0640 /etc/orbit/btc/rpc.password
sudo chgrp orbit-btc /etc/orbit/btc/rpc.password
sudo sh install.sh btc --pair
```

Proceed to [pairing](#4-pair-each-collector). Check with `sudo systemctl status orbit-agent@btc`. Compare the displayed height and peer count with the two local commands. When the node is pruning, older block details can be unavailable.

### Monero VM

Check the running daemon from its authorized local console using `status`, or use the following command where supported.

```sh
monerod status
sudo sh install.sh xmr
```

1. Choose **2** and enter the collector URL. The usual local daemon URL is `http://localhost:18081`. Leave the local RPC username empty if your daemon permits unauthenticated loopback access. If `monerod` uses `rpc-login`, enter its username and the absolute path of a protected file containing only the password. Orbit automatically uses HTTP Digest for the daemon. A mining token belongs in a separate file.
2. A [restricted RPC endpoint](https://docs.getmonero.org/interacting/monerod-reference/) may omit peer details or network totals. Keep restrictions in place and verify what the service can read. A working height display can coexist with missing traffic dots.
3. Leave both optional mining inputs blank for a node-only installation. For [XMRig](https://xmrig.com/docs/miner/config/api), enter its existing local API base URL and, if required, the absolute path to a protected file with its bearer token. Orbit requests `/2/summary`. Keep that interface local and restricted.
4. For [P2Pool](https://github.com/SChernykh/p2pool), enter the absolute path of its local stratum JSON file, typically `local/stratum` inside the configured API directory. Orbit reads this file. It does not control mining. Data more than two minutes old is flagged as stale.
5. The service group is `orbit-xmr`. Grant only the read access needed to the selected files and search access on their parent directories. The displayed mining status can differ between the built-in miner, XMRig and P2Pool. These sources can describe the same work, so their hash rates should never be added together.

If you specified `/etc/orbit/xmr/rpc.password` and the initial local check stopped because that file was missing, create it now. Enter the existing Monero RPC password alone on one line. These commands apply to the `xmr` example instance.

```sh
sudo nano /etc/orbit/xmr/rpc.password
sudo chmod 0640 /etc/orbit/xmr/rpc.password
sudo chgrp orbit-xmr /etc/orbit/xmr/rpc.password
sudo sh install.sh xmr --pair
```

Proceed to [pairing](#4-pair-each-collector). Check with `sudo systemctl status orbit-agent@xmr`. Compare the daemon's chain length to Orbit's tip index. The index starts at zero and is one less than the length. If optional mining files become accessible after setup, restart this service.

### XRP Ledger VM

Check the local server with the installed command-line client.

```sh
xrpld server_info
```

For versions before the [executable rename](https://xrpl.org/blog/2026/xrpld-3.2.0), use `rippled server_info`.

```sh
sudo sh install.sh xrp
```

1. Choose **3** and enter the collector URL. The wizard suggests `http://localhost:5005`. Verify the local HTTP JSON-RPC port in your server configuration. A WebSocket or peer port will not work for this input.
2. Supply local HTTP Basic credentials only if your existing endpoint uses them. Otherwise leave the username blank. For a password file, use the same procedure as Bitcoin with the `xrp` instance and `orbit-xrp` service group.
3. Optionally enter the absolute path of the dedicated ledger data directory. Leave it blank to avoid scans, especially while testing network storage. When enabled the collector measures apparent file sizes in the background approximately hourly. The service needs read and directory traversal permissions. Avoid granting access to key files or unrelated data.
4. [Server information](https://xrpl.org/docs/references/http-websocket-apis/public-api-methods/server-info-methods/server_info) covers peer count and validated ledger data. [Peer metrics](https://xrpl.org/docs/references/http-websocket-apis/admin-api-methods/peer-management-methods/peers) and validator details can require administrative access. Orbit uses only supported calls and leaves unavailable values unknown. Keep administrative interfaces local.

Proceed to pairing. Check with `sudo systemctl status orbit-agent@xrp`. Compare Orbit's ledger number to the validated sequence. A recently closed ledger may still be awaiting validation.

## 4. Pair each collector

1. Wait until the installer has checked the local node. In your authenticated Orbit dashboard, open **Manage → Nodes → Pair a collector**. Give the node a descriptive name, select its coin and choose **Create pairing code**.
2. Verify the collector **CA fingerprint** against the trusted dashboard console. The CA is the authority that issues collector identities. This fingerprint differs from the browser HTTPS fingerprint. Use the line labeled **Orbit collector CA SHA-256** in `docker compose logs orbit`.
3. Paste that fingerprint at the node VM prompt. Then paste the one-time pairing code into the hidden input. The code expires after ten minutes and is lost if the dashboard restarts. Never enter the dashboard login key or a cryptocurrency wallet key.
4. The collector verifies the trusted issuer before sending the invitation. It creates a private key locally and receives a certificate. On later connections both endpoints verify each other using mutual TLS. The agent requests renewal in the final 30 days of a normal 90-day certificate. Leave the service running for automatic renewal.
5. In **Manage → Nodes** choose **Refresh**. Confirm that the collector is online. Open **Live** to inspect actual readings. Repeat with a new invitation on the next VM.

If setup stops before pairing, correct the local issue and run `sudo sh install.sh btc --pair` with the correct instance name. Use `--configure` to repeat the wizard. Never reuse an identity file across machines. A lost, expired or revoked identity requires a fresh pairing. Revoke the old registration before replacing the local identity.

## 5. Verify, tune and maintain

- Compare the live display with the local status commands. Check the first peer activity after at least two samples. The initial counter establishes a baseline. No packets are captured.
- In **Manage → Nodes**, choose the live default or a per-node polling interval. The requested default is 250 ms with a viewer. The agent slows to five seconds without a live viewer and backs off on slow calls or failure. Check CPU use and RPC latency before selecting a faster interval.
- Open **Manage → History** after a full minute. The dashboard stores aggregate minute summaries. Simulation traffic is excluded.
- To examine the service privately, use `sudo journalctl -u orbit-agent@btc -n 40 --no-pager` with the appropriate instance name. Never publish logs or identity files. To check local access independently, run `sudo -u orbit-btc /usr/local/lib/orbit/btc check -config /etc/orbit/btc/config.json` with the corresponding instance paths.
- For optional origin detection, edit the local configuration described in [the agent reference](../install/README.md) and restart the service. An empty origin field makes no external request. You can point each family at a local file maintained by your network tooling or a trusted HTTPS endpoint returning the public address as plain text. The latter sees the VM's egress address. The check runs on startup and every ten minutes. It measures the VM's route and can differ from a daemon using a separate proxy.
- A map needs a configured origin or fallback and a [local geolocation database](INSTALLATION.md) for ordinary peer locations. Without enough location information, peers remain in Connections. Tor and I2P markers are symbolic.

| Symptom | Check |
| --- | --- |
| Local check fails | Correct coin, RPC port, authentication, absolute file paths, service group permissions and node readiness. |
| Invitation rejected | Fresh code for this coin, trusted collector fingerprint, clock synchronization, port 8444 and dashboard availability. |
| Disconnected | Service status, dashboard reachability, certificate expiry, paused or revoked registration. |
| Connected but node unavailable | Check that the cryptocurrency daemon is running locally and permits the required RPCs. |
| Peer counts without moving dots | Peer details might be restricted or unchanged, or locations may be unknown. Inspect Connections. |
| Missing data after an outage | Wait for a new baseline. A disconnected period is a gap and should never be filled with simulation. |

See the [installation reference](../install/README.md), [adapter limitations](COLLECTOR.md) and [security model](SECURITY.md) for operational details.
