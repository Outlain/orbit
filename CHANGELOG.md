# Changelog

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
