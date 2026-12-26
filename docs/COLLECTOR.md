# What each Orbit collector reads

**v1.0.0-beta.3** includes Go adapters for Bitcoin Core, Monero and XRP Ledger. See [the installation guide for each node](NODE-SETUP.md) for pairing and configuration. This page explains the readings and their limits.

## What runs beside a node

Each node instance needs its own collector. The configuration wizard looks for supported local processes and asks the operator to confirm the application and endpoint. Pairing assigns each instance a unique node ID. Two instances of the same coin must have different IDs.

Each adapter asks its node application for statistics using a fixed set of local API calls. Operating system updates, SSH, unrelated containers and the collector’s own traffic stay out of peer statistics. There is no packet capture or extra agent on a Tor or I2P router. Each collector initiates an encrypted connection to Orbit using [the collector protocol](PROTOCOL.md).

Keep node credentials local. Restrict administrative endpoints to the node host, limit available methods where supported and never grant wallet access to the dashboard. When peer access is denied, Orbit keeps available totals, marks missing fields unavailable and reports a short issue code. Keep access restrictions in place.

## Translating node reports

The [snapshot schema](../shared/node-snapshot.schema.json) gives the fields, units and synthetic examples for all three adapters. A peer address can be used to look up an approximate location on the dashboard. The agent filters local and special-use addresses, ports and anonymous destinations. It assigns random aliases so the dashboard never needs a node's internal connection IDs. A new connection, reset counter, decrease in connection age or collector reconnect starts a new baseline.

The requested sampling interval applies to peer traffic. The agent refreshes health, totals, mining and recent blocks or ledgers roughly every five seconds. It caches entries by hash and checks parent links on backfill. Permission failures on peer methods also slow that check to five seconds. A snapshot contains at most 1,024 peer entries. A shorter list than the available total is marked partial. A full list with zero entries means there are no connected peers.

Local RPC and XMRig URLs must use loopback. Redirects, credentials in URLs and system proxy variables are excluded. The client limits a response to 8 MiB and a single HTTP call to three seconds. Configure node access locally. The dashboard cannot change credentials, endpoints or methods.

### Bitcoin Core

Use the base address of the local [Bitcoin Core RPC server](https://bitcoincore.org/en/doc/31.0.0/rpc/network/getpeerinfo/). Supply a cookie file, which the agent rereads for rotation, or a username and password file. A dedicated account restricted to the methods below limits access further. The agent discards transaction identifiers and customized user-agent comments.

| Local call | Orbit fields and interpretation |
| --- | --- |
| `getnetworkinfo`, `uptime` | Software version, total connections and application uptime in seconds. |
| `getpeerinfo` | Track a connection by its local ID and connection time. Translate `onion` to `tor` and preserve I2P. Use `inbound` for who connected, `bytesrecv` and `bytessent` for activity, and convert available `pingtime` from seconds to milliseconds. |
| `getnettotals` | Node-wide cumulative sent and received bytes. |
| `getblockchaininfo` | Network, latest block height and hash, time, verification progress, headers, initial download and pruning state. Label `size_on_disk` as `blocks_undo` because indexes and chain state are separate. |
| `getblock` with verbosity 1 | Recent active-chain blocks with parent, timestamp, transaction count including the reward transaction, size and weight in Bitcoin weight units. Discard transaction identifiers. |
| `getmempoolinfo`, `estimatesmartfee` | Pending transaction count, virtual bytes and memory usage. Convert a fee estimate from BTC per thousand virtual bytes to satoshis per virtual byte by multiplying by 100,000. Keep the actual target and return null for an unavailable estimate. |

### Monero

Use the local [monerod RPC](https://docs.getmonero.org/rpc-library/monerod-rpc/) base address. A trailing `/json_rpc` is accepted. If the daemon uses `rpc-login`, enter the same username and point the collector to a protected file containing only the password. Orbit uses HTTP Digest authentication for that endpoint. Leave both settings blank for an existing local endpoint without authentication. Keep the interface limited to loopback. When a restricted endpoint hides details, Orbit reports those fields as unavailable.

| Local call | Orbit fields and interpretation |
| --- | --- |
| `get_info` | Network, software, start time, pool size, sync flags and database bytes. Keep the reported chain length. The latest block index is one less than a positive length. Treat a zero target as unknown. Flag responses sourced from a bootstrap node. |
| `get_connections` | Map connection IDs to temporary aliases. Resolve the network using the daemon’s address type. Read `incoming`, `live_time`, `recv_count` and `send_count`. Do not guess missing latency or infer the underlying IP family of private routes. |
| `/get_net_stats` | Application totals from `total_bytes_in` and `total_bytes_out` when allowed. Restricted access can hide these or peer details. |
| `get_block_headers_range` | Up to twelve non-orphan headers. Include parent hash, timestamp, `num_txes` excluding the mining reward, and block weight in bytes. Leave serialized size unknown unless independently measured. |

#### Optional mining sources

- **[XMRig](https://xmrig.com/docs/miner/api)** — Enter its local HTTP base URL and, if required, its bearer token file. Orbit reads `/2/summary` for current status, version, uptime, share counts and 10-second, 60-second and 15-minute hash rates. Mining mode stays unknown unless explicitly reported. Orbit discards pool endpoints, worker names and wallet identifiers.
- **[P2Pool](https://github.com/SChernykh/p2pool)** — Point the collector to the `local/stratum` JSON file produced by P2Pool's local API. Orbit uses connection count, share counts and rolling hash rates. It marks the file stale when its modification time is more than two minutes old or over one minute in the future. A missing file is unavailable.
- **Built-in miner** — `/mining_status` only describes mining performed directly by the daemon. A disabled built-in miner can coexist with an active XMRig process.

These sources are independent. The same work can appear in more than one, so never add the hash rates together. An unconfigured source is represented by a null value.

### XRP Ledger

The reference server is [`xrpld` as of version 3.2.0](https://xrpl.org/blog/2026/xrpld-3.2.0). The installer also recognizes `rippled`. Use a local HTTP JSON-RPC endpoint. [Peer metrics](https://xrpl.org/docs/references/http-websocket-apis/admin-api-methods/peer-management-methods/peers) and validator details can require administrative access. Keep those permissions local.

| Local call | Orbit fields and interpretation |
| --- | --- |
| `server_info` | Version, uptime, network, peer count, server state, stored ledger ranges, quorum and previous consensus round. Use the validated ledger’s sequence, hash, age and fee. Leave progress null. A closed ledger can still be awaiting validation. |
| `peers` | Requires local administrative access. Read direction when present, latency, uptime, and per-connection `metrics.total_bytes_recv` and `metrics.total_bytes_sent`. With limited permissions show the peer count and mark details unavailable. |
| `ledger` | Fetch recent ledgers by hash and verify validation before accepting history. Record sequence, hash, parent when known, close time and transaction count. Convert ledger seconds to Unix time by adding 946684800. |
| `validators` | When authorized locally, report the count of trusted validator keys. Keep the quorum separate. Do not send individual keys. |

An optional absolute ledger directory enables a background scan of regular file sizes, at most hourly. Orbit skips symlinks. The sum is the apparent file size and can differ from physical disk usage. Leave the path blank to avoid scans on expensive network storage. Node-wide byte counters remain unavailable.

## Adapter checks

Run `go test -race ./collector/adapters` from the repository root. The default tests start temporary RPC servers with synthetic responses and check the schema, restricted peer methods, exact counters, mining sources, connection resets, same-height tip replacements, endpoint restrictions and privacy filters.

To test installed daemon binaries independently, set any of the following variables to **absolute paths to verified executables** on a Linux test machine. Replace the example paths with your own.

```sh
export ORBIT_TEST_BITCOIND=/path/to/bitcoind
export ORBIT_TEST_MONEROD=/path/to/monerod
export ORBIT_TEST_XRPLD=/path/to/xrpld
go test -count=1 -race -v -timeout 120s -run TestOfflineDaemons ./collector/adapters
```

The test uses disposable data folders with loopback RPC, peer networking disabled and no existing node configuration. Missing variables skip their corresponding tests. These checks cover isolated Bitcoin Core and Monero regression-test nodes and XRP Ledger standalone mode. The Monero checks include a second process with a one-time Digest password in a private temporary file. They do not measure mainnet behavior or establish a safe polling interval for a loaded node. Compare the dashboard against your own node's readings and measure CPU and response times during sync before selecting a shorter interval.
