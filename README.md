# Orbit

**Explore a simulated Bitcoin, Monero and XRP Ledger network on a globe or flat map.** Follow traffic between peers, inspect a single node and replay block or ledger validation.

**v0.1.0 is a visualization prototype.** All activity, locations, network health and mining values are simulated in your browser. This release has no connection to real nodes or wallets. No registration, API keys, package installation or blockchain download is required.

## Try it locally

Download the [source ZIP](https://github.com/Outlain/orbit/archive/refs/heads/main.zip), extract it and open `frontend/index.html` in a recent browser. The simulation includes its own map data and font. To use a consistent local address for saved settings, serve the files from the repository root with Python 3.

```sh
python3 -m http.server 8080 --bind localhost --directory frontend
```

Open [Orbit](http://localhost:8080/) or [try a flat map with three origins and two boats](http://localhost:8080/?view=map&markers=boats&vpn=demo). Stop the server with Ctrl+C.

### Docker from GitHub Container Registry

The [public image](https://github.com/Outlain/orbit/pkgs/container/orbit) supports Linux AMD64 and ARM64. On Linux, pull the version you want and start it on the local machine. This path requires no checkout, GitHub sign-in or local build.

```sh
docker pull ghcr.io/outlain/orbit:v0.1.0
export ORBIT_BIND="$(getent ahostsv4 localhost | awk 'NR==1 {print $1}')"
docker run --rm --name orbit --read-only --tmpfs /tmp:rw,noexec,nosuid,size=16m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges:true \
  -p "${ORBIT_BIND:?Missing loopback address}:8080:8080" ghcr.io/outlain/orbit:v0.1.0
```

Open [the dashboard](http://localhost:8080/). Press Ctrl+C to stop the container. For a persistent service, local modifications or a source build, see the [Docker Compose and installation guide](docs/INSTALLATION.md).

## What to explore

- **All nodes** combines three simulated nodes. Select a coin to inspect its peers, storage, recent history and insights.
- **Network view** switches between the rotating globe and a flat map. Use the controls on the visualization or open Settings.
- **Tor and I2P** can appear as satellites, islands or boats. Select either marker to inspect connections. These positions are symbolic.
- **Simulation** lets you test separate node origins, conflicting IPv4 and IPv6 locations, failed lookups and missing peer reports.
- **Traffic polling** groups synthetic byte counts into moving dots. Compare five sampling intervals, change dot speed or choose a fixed size.

Display preferences stay in your current browser when storage is available. See [visualization controls](docs/VISUALIZATION.md) and [simulation scenarios](simulation/README.md).

## Project status

The frontend is usable today. A Go service, local node collectors, mutual TLS, synchronized settings, 30 days of SQLite history and encrypted recovery are planned. The design documents describe targets for development.

| Topic | Guide |
| --- | --- |
| Installation and Docker | [Run the simulation](docs/INSTALLATION.md) |
| Project direction | [Architecture](docs/ARCHITECTURE.md) · [Roadmap](docs/ROADMAP.md) · [Changelog](CHANGELOG.md) |
| Future node support | [Collector mappings](docs/COLLECTOR.md) · [Protocol](docs/PROTOCOL.md) · [Draft snapshot schema](shared/node-snapshot.schema.json) |
| Privacy and recovery | [Security](docs/SECURITY.md) · [Storage](docs/DATABASE.md) · [Backups](docs/BACKUP.md) |

## Contributing

Run `node --test tests/*.test.mjs` with Node.js 22 or later. No npm install is needed. See [contribution guidance](AGENTS.md). Use synthetic data for examples, issues and test cases. Keep personal network details, keys, logs and deployment files out of public submissions.

Orbit is released under the [MIT License](LICENSE). See [third-party notices](NOTICE.md) for bundled assets.
