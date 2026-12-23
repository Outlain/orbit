# Orbit

**One self-hosted dashboard for simulated Bitcoin, Monero and XRP Ledger nodes.** Switch between an interactive globe and a flat map. Inspect individual nodes, watch traffic and replay block or ledger validation.

**v0.2.0 adds a Go HTTPS server, sign-in and synchronized settings.** Sign in to the same Orbit server on your phone and desktop. Change a color, speed or map setting on one device and the other updates without reloading. The dashboard stores one shared profile in SQLite on your own machine.

All node data is **simulated**. Live collectors, pairing, 30 days of historical statistics and built-in encrypted backups are [future releases](docs/ROADMAP.md). No wallet, node login or blockchain download is required.

## Run the dashboard

The [installation guide](docs/INSTALLATION.md) covers a private network, custom certificates, persistent storage, upgrades and troubleshooting. Use the [public container image](https://github.com/Outlain/orbit/pkgs/container/orbit) on Linux AMD64 or ARM64. No local build or GitHub login is needed.

For a quick test on a Linux computer with Docker Compose, use a fresh directory. This example binds only to the same computer. Use [the network setup](docs/INSTALLATION.md#2-choose-who-can-connect) for access from another device.

```sh
mkdir orbit
cd orbit
curl -fsSLo compose.yaml https://raw.githubusercontent.com/Outlain/orbit/v0.2.0/deploy/compose.yaml
printf 'ORBIT_BIND=%s\n' "$(getent ahostsv4 localhost | awk 'NR==1 {print $1}')" > .env
docker compose pull
docker compose up -d
docker compose logs orbit
docker compose exec orbit /orbit key
```

Open [Orbit over HTTPS](https://localhost:8443/). Compare the certificate's SHA-256 fingerprint with the one in the server logs before entering the dashboard key. Keep the key private. After signing in, open **Settings** and check for **Synced**.

## Explore offline

Download the [source archive](https://github.com/Outlain/orbit/archive/refs/tags/v0.2.0.zip), extract it and open `frontend/index.html`. This standalone option saves preferences in the current browser where available. To serve it with a stable local address, run this from the repository root.

```sh
python3 -m http.server 8080 --bind localhost --directory frontend
```

Try [a flat map with three origins and two boats](http://localhost:8080/?view=map&markers=boats&vpn=demo). Stop the server with Ctrl+C. Both options use the same bundled renderer, font, maps and simulation.

## What to explore

- **All nodes** combines three simulated nodes. Select a coin to inspect its peers, storage, recent blocks or ledgers and insights.
- **Network view** switches between the rotating globe and a flat map.
- **Tor and I2P** appear as satellites, islands or boats. Their positions are symbolic.
- **Simulation** lets you test separate origins, conflicting IPv4 and IPv6 locations, failed lookups and missing peer reports.
- **Traffic polling** groups synthetic byte counts into moving dots. Compare five sampling intervals, change dot speed or choose a fixed size.

| Topic | Guide |
| --- | --- |
| Set up the dashboard | [Installation](docs/INSTALLATION.md) · [Settings and visualization](docs/VISUALIZATION.md) · [Simulation scenarios](simulation/README.md) |
| Prepare node machines | [Node setup by coin](docs/NODE-SETUP.md) · [Future collectors](docs/COLLECTOR.md) |
| Design and development | [Backend](backend/README.md) · [Architecture](docs/ARCHITECTURE.md) · [Roadmap](docs/ROADMAP.md) · [Changelog](CHANGELOG.md) |
| Future data contract | [Protocol](docs/PROTOCOL.md) · [Draft snapshot schema](shared/node-snapshot.schema.json) |
| Privacy and recovery | [Security](docs/SECURITY.md) · [Storage](docs/DATABASE.md) · [Backups](docs/BACKUP.md) |

## Contributing

Start with the latest code on GitHub. See [contribution guidance](AGENTS.md) for testing and releases. Keep personal network details, keys, logs and deployment files out of public submissions.

Orbit is released under the [MIT License](LICENSE). See [third-party notices](NOTICE.md) for bundled assets.
