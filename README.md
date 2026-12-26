# Orbit

**One private dashboard for Bitcoin Core, Monero and XRP Ledger nodes.** Watch measured peer activity on a globe or flat map, inspect recent blocks and validated ledgers, and compare the last 30 days of traffic. Use a phone or desktop to control the same dashboard.

[Get v1.0.0-beta.3](https://github.com/Outlain/orbit/releases/tag/v1.0.0-beta.3) · [Install the dashboard](docs/INSTALLATION.md) · [Connect each VM](docs/NODE-SETUP.md) · [What was tested](docs/TESTING.md)

**Already running beta.1 or beta.2?** [Upgrade only the dashboard](docs/INSTALLATION.md#upgrade-from-beta1-or-beta2). Keep your existing agents, pairings and data volume. For a fresh install, start below.

This is a **prerelease for trusted private networks**. One Go collector runs beside each node. It reads a fixed set of local monitoring calls and opens an outbound encrypted connection to Orbit. Keep wallets, node credentials and your own deployment files off GitHub.

## Start here

| Where | Instructions |
| --- | --- |
| Dashboard VM | [Run the public Docker image](docs/INSTALLATION.md) and keep its persistent volume. |
| Bitcoin VM | [Set up Bitcoin Core monitoring](docs/NODE-SETUP.md#bitcoin-vm) using local RPC authentication. |
| Monero VM | [Set up the daemon and optional XMRig or P2Pool](docs/NODE-SETUP.md#monero-vm). |
| XRP Ledger VM | [Set up ledger monitoring](docs/NODE-SETUP.md#xrp-ledger-vm). Peer details depend on local permissions. |
| Browser | [Sign in and pair](docs/NODE-SETUP.md#4-pair-each-collector) using **Manage → Nodes**. |

The [public image](https://github.com/Outlain/orbit/pkgs/container/orbit) and native Linux agents support AMD64 and ARM64. No local compilation is needed.

```sh
docker pull ghcr.io/outlain/orbit:v1.0.0-beta.3
```

Pulling downloads the image. [Configure the two ports and data volume](docs/INSTALLATION.md) before starting it. Browser HTTPS defaults to 8443. Pairing and authenticated collector traffic use 8444. Each node VM needs only outbound access to that collector port.

## One node or many

Pair only the nodes you run. Bitcoin alone, Bitcoin plus Monero and several Bitcoin instances are all supported. Each registration has its own identity and history. No placeholder collector is required.

Open the **magnifying glass** beside the navigation bar. [Browse nodes](docs/VISUALIZATION.md#browse-and-organize-nodes) lets you search across installations, group by coin, origin or custom label, set individual colors and hide selected routes on the globe or flat map. Hidden nodes continue reporting. These choices synchronize across devices and work in Simulation too.

The new [compact live stream](docs/PROTOCOL.md#compact-browser-stream) starts with the roster, then sends changes. The dashboard still accepts beta.1 agents. The server allows 256 registrations including revoked ones. Performance depends on active peers, refresh speed and open viewers. See [measurements and limitations](docs/TESTING.md).

## What appears on the map

- **Live** starts empty. A pair of successive readings establishes how many bytes moved in each direction per connection. Dots represent activity within a sampling window. The default request interval is 250 ms with a viewer.
- A [local City or Country MMDB file](docs/INSTALLATION.md#6-place-live-connections-on-the-map) supplies approximate locations. Choose a fallback for your own pin or opt in to an origin lookup. Unknown locations stay in Connections. Tor and I2P markers are symbolic.
- **Simulation** has three example nodes and its own settings. Both modes use the same globe, flat map and animation code. A missing live reading never triggers simulated activity.
- **Manage** lets you pair, pause, revoke and tune individual collectors, read history and download or restore an encrypted backup. Settings synchronize across signed-in devices on the same server.

## Try it without any nodes

Download the [source archive](https://github.com/Outlain/orbit/archive/refs/tags/v1.0.0-beta.3.zip), extract it and open `frontend/index.html`. This offline option keeps preferences in the current browser where available. To serve it with a stable local address, run the following from the repository root.

```sh
python3 -m http.server 8080 --bind localhost --directory frontend
```

Try [a flat map with separate origins and two boats](http://localhost:8080/?view=map&markers=boats&vpn=demo). Stop the server with Ctrl+C. The hosted version includes all the same [simulation scenarios](simulation/README.md).

## Documentation

| Topic | Guide |
| --- | --- |
| Operations | [Settings](docs/VISUALIZATION.md) · [Storage](docs/DATABASE.md) · [Recovery](docs/BACKUP.md) · [Security](docs/SECURITY.md) |
| Collector | [Data sources and permissions](docs/COLLECTOR.md) · [Service and configuration](install/README.md) |
| Design | [Architecture](docs/ARCHITECTURE.md) · [Protocol](docs/PROTOCOL.md) · [Snapshot schema](shared/node-snapshot.schema.json) |
| Development | [Build](backend/README.md) · [Tests](docs/TESTING.md) · [Contributing](AGENTS.md) · [Roadmap](docs/ROADMAP.md) · [Changes](CHANGELOG.md) |

Orbit is released under the [MIT License](LICENSE). See [third-party notices](NOTICE.md) for bundled assets and dependencies.
