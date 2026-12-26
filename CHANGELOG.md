# Changelog

## v1.0.0-beta.3 — Sharper globe, flat map and blocks

- Sharpen the globe and flat map on high-density screens. Use up to 3× resolution with a 3.2 megapixel target for large canvases. The new offline coastline bands supply finer dots and a smaller download.
- Cache the sky, soften the atmosphere and draw a faint geographic grid. On individual globes, move a single origin into the uptime area. Keep separate pins and labels for split origins. Mark last-known and fallback locations in the single-origin caption.
- Refine typography, coin badges and the connection chart. Give blocks a fine dot texture and keep their resting labels out of the rotating 3D layer.
- [Upgrade the dashboard](docs/INSTALLATION.md#upgrade-from-beta1-or-beta2) without replacing or pairing beta.1 or beta.2 agents again. Polling, traffic reporting and the beta.2 settings format stay the same.

## v1.0.0-beta.2 — Organize and filter nodes

- Group the node directory and overview by coin, primary map location or a custom label. Search by name, ticker, location or group. Large rosters use a compact tab bar.
- Choose colors for individual instances of the same coin. Show or hide individual nodes and groups on the overview without interrupting monitoring.
- Synchronize these settings between browsers within each mode and preserve them in encrypted backups. The offline simulator saves them locally.
- Send updated counters and changed rows after an initial live roster. Keep the original full feed available for compatible clients. Restart animation baselines after missed updates.
- Added [tests and measurements](docs/TESTING.md) and [upgrade instructions](docs/INSTALLATION.md#upgrade-from-beta1-or-beta2). Existing beta.1 collectors continue working. Back up the data volume before changing the dashboard image.

## v1.0.0-beta.1 — Live node monitoring

- Added local Go collectors for Bitcoin Core, Monero and XRP Ledger, with optional Monero mining statistics. Paired collectors send readings over mutually authenticated WebSockets.
- Added live maps, measured traffic and recent blocks or ledgers. Kept the standalone simulation and separated the two hosted settings profiles. Added local geographic lookup and optional origin checks.
- Added one-use invitations, automatic collector renewal, per-node polling, pause and revocation. Added 30 days of minute summaries and passphrase-encrypted export and restore.
- Added a Linux systemd installer, AMD64 and ARM64 downloads, checksums and a [guide for each VM](docs/NODE-SETUP.md). Existing dashboard operators should read the [upgrade instructions](docs/INSTALLATION.md#upgrading-from-v020) for the new port.
- See [test coverage and limitations](docs/TESTING.md) before deploying on a private network.

## v0.2.0 — Shared dashboard settings

- Added a Go HTTPS dashboard, generated or custom certificates, private sign-in key, session expiry, sign-out and key rotation.
- Added SQLite storage and two-way synchronization of display, animation, sampling, location, traffic and mining settings across signed-in devices.
- Preserved standalone simulation and temporary URL previews. Added persistence of mining visibility and simulated traffic level.
- Added [dashboard installation](docs/INSTALLATION.md), [per-VM preparation](docs/NODE-SETUP.md), container restart checks and browser tests for desktop and mobile layouts.
- Replaced the HTTP-only image with a non-root HTTPS image on port 8443. Use a persistent data volume. Earlier local browser preferences remain separate.

- Added a public image pull check against the tagged frontend and made the prebuilt image the first Docker option.

## v0.1.0 — Visualization prototype

- Added a standalone simulation for Bitcoin Core, Monero and XRP Ledger, with combined and per-node dashboards.
- Added a rotating globe and a flat map, animated traffic, configurable colors and symbolic Tor and I2P markers.
- Added peer filters, VPN location scenarios, sampling comparisons and block or ledger validation replays.
- Included a proposed collector contract, synthetic examples, deployment instructions and automated tests.

This version is a demonstration. Live node integration, shared settings, historical storage, pairing and backups are planned.
