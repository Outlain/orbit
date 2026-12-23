# Collector design

**Status** — Orbit v0.2.0 serves the simulation and synchronizes settings through a Go dashboard. The following design describes future Go collectors. This release has no collector installer, pairing endpoint or live node integration. For local checks, see [Prepare a node](NODE-SETUP.md).

## What runs beside a node

The design uses one collector per node instance. The proposed installer looks for supported local node services and asks the operator to choose the application and endpoint if detection is ambiguous. Assign a unique node ID during pairing. Two instances of the same coin must have different IDs.

Each adapter asks its node application for statistics using a fixed set of local API calls. Operating system updates, SSH, unrelated containers and the collector’s own traffic stay out of peer statistics. There is no packet capture or extra agent on a Tor or I2P router. Each collector initiates an encrypted connection to Orbit using [the proposed protocol](PROTOCOL.md).

Keep node credentials local. Restrict administrative endpoints to the node host, limit available methods where supported and never grant wallet access to the dashboard. If a method is denied, keep available totals, mark the missing data and report a short issue code. Never increase permissions automatically.

## Translating node reports

The [snapshot schema](../shared/node-snapshot.schema.json) gives the fields, units and synthetic examples for all three adapters. The mappings below are implementation targets. Verify each against recorded, sanitized fixtures for the supported daemon versions before claiming live support.

### Bitcoin Core

| Local call | Orbit fields and interpretation |
| --- | --- |
| `getnetworkinfo`, `uptime` | Software version, total connections and application uptime in seconds. |
| `getpeerinfo` | Track a connection by its local ID and connection time. Translate `onion` to `tor` and preserve I2P. Use `inbound` for who connected, `bytesrecv` and `bytessent` for activity, and convert available `pingtime` from seconds to milliseconds. |
| `getnettotals` | Node-wide cumulative sent and received bytes. |
| `getblockchaininfo` | Network, latest block height and hash, time, verification progress, headers, initial download and pruning state. Label `size_on_disk` as `blocks_undo` because indexes and chain state are separate. |
| `getblock` with verbosity 1 | Recent active-chain blocks with parent, timestamp, transaction count including the reward transaction, size and weight in Bitcoin weight units. Discard transaction identifiers. |
| `getmempoolinfo`, `estimatesmartfee` | Pending transaction count, virtual bytes and memory usage. Convert a fee estimate from BTC per thousand virtual bytes to satoshis per virtual byte by multiplying by 100,000. Keep the actual target and return null for an unavailable estimate. |

### Monero

| Local call | Orbit fields and interpretation |
| --- | --- |
| `get_info` | Network, software, start time, pool size, sync flags and database bytes. Keep the reported chain length. The latest block index is one less than a positive length. Treat a zero target as unknown. Flag responses sourced from a bootstrap node. |
| `get_connections` | Map connection IDs to temporary aliases. Resolve the network using the daemon’s address type. Read `incoming`, `live_time`, `recv_count` and `send_count`. Do not guess missing latency or infer the underlying IP family of private routes. |
| `/get_net_stats` | Application totals from `total_bytes_in` and `total_bytes_out` when allowed. Restricted access can hide these or peer details. |
| `get_block_headers_range` | Up to twelve non-orphan headers. Include parent hash, timestamp, `num_txes` excluding the mining reward, and block weight in bytes. Leave serialized size unknown unless independently measured. |

Optional mining sources are independent. Use XMRig’s read-only summary for version, mode when known, uptime, share counts and 10-second, 60-second and 15-minute hash rates. Use P2Pool’s local stratum data for miners, shares, file freshness and rolling rates. The same work can appear in both sources, so never add the rates together. The daemon’s `/mining_status` covers its built-in miner only. Leave unconfigured sources null and mark stale or unreachable sources explicitly. Never infer mining from CPU load.

### XRP Ledger

The reference server is [`xrpld` as of version 3.2.0](https://xrpl.org/blog/2026/xrpld-3.2.0). Account for the older `rippled` name during discovery. Confirm the software version and capabilities before selecting an adapter.

| Local call | Orbit fields and interpretation |
| --- | --- |
| `server_info` | Version, uptime, network, peer count, server state, stored ledger ranges, quorum and previous consensus round. Use the validated ledger’s sequence, hash, age and fee. Leave progress null. A closed ledger can still be awaiting validation. |
| `peers` | Requires local administrative access. Read direction when present, latency, uptime, and per-connection `metrics.total_bytes_recv` and `metrics.total_bytes_sent`. With limited permissions show the peer count and mark details unavailable. |
| Ledger subscription or `ledger` | Use validated ledger events, backfill gaps and verify validation before accepting history. Record sequence, hash, parent when known, close time and transaction count. Convert ledger seconds to Unix time by adding 946684800. |
| `validators` | When authorized locally, report the count of trusted validator keys. Keep the quorum separate. Do not send individual keys. |

If storage measurement is enabled, measure only the locally configured ledger data directory and use scope `data_dir`. Retained ledger ranges alone do not determine disk use. Leave node-wide byte counters null if unavailable.

## Adapter checks

Before enabling live monitoring, compare against direct node readings and measure CPU, latency and bandwidth during sync and steady operation. Test denied methods, idle peers, reconnections, counter resets, stale mining data, duplicate peer addresses, private routes and same-height chain replacements. Confirm unrelated host traffic cannot create an activity dot.
