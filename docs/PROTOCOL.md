# Orbit monitoring protocol

This page describes the v1.0.0-beta.2 implementation. The [snapshot schema](../shared/node-snapshot.schema.json) has its own format version. See [the adapter reference](COLLECTOR.md) for what each daemon supplies.

## Agent connection

Agents initiate all connections to the collector listener on TCP 8444 by default. Enroll over HTTPS using the [pinned collector authority](SECURITY.md). All requests use TLS 1.3. Pairing is the only collector action available before certificate authentication. The listener rejects requests carrying a browser Origin header.

| Route | Request and result |
| --- | --- |
| `POST /pair` | JSON fields `code`, `coin` and `csr` (PEM certificate signing request). Returns the assigned `id`, PEM `certificate` and PEM `ca`. |
| `POST /renew` | Send a new `csr` over mutual TLS with the existing key. Returns the same response shape. |
| `GET /stream` | Upgrade to a secure WebSocket with an active registered client certificate. One stream per registered identity. Reconnection supersedes the older stream. |

## Agent messages

The agent sends JSON text frames. Every frame includes a `type`, a `seq` number starting at 1 on each stream and increasing by one, and `ms`, the effective sampling interval in milliseconds. Use the [sender](../collector/cmd/orbit-agent/stream.go) and [receiver](../backend/stream.go) as implementation references.

| Type | Payload and handling |
| --- | --- |
| `snapshot` | A full `snapshot` object. Required for initial readings and after loss of the baseline. The node ID and coin must match the certificate registration. |
| `delta` | `sampled_at`, `changed` with complete new or changed peer entries and `closed` with removed aliases. Only a complete baseline permits peer changes. Empty lists convey a quiet interval. |
| `offline` | The agent could not read the node. Discard its active baseline. The dashboard can still distinguish a connected collector from a working daemon. |

The agent sends a fresh full report when non-peer fields change, when detail is incomplete and at least about every 15 seconds while successfully sampling. Partial reports describe available entries only. Missing peers on partial reports do not prove a connection closed.

The server checks each reconstructed snapshot against the schema and [additional constraints](../shared/validate.go). A sequence gap, invalid state, oversized frame (over 2 MiB), missed read deadline (22 seconds), prolonged lack of full snapshots or excess message rate closes the connection. The rate budget refills at 20 frames per second. The collector reconnects with backoff and establishes a new baseline.

The sole control message from the server is a polling request such as `{"type":"poll","ms":250}`. With viewers, supported requests are 100, 250, 500, 1000 and 2000 ms. Without live viewers the server requests 5000 ms. The agent can increase its effective interval to protect the node. Commands cannot specify paths, URLs or RPC methods.

## Counters and locations

- `null` means unavailable. Zero indicates a measured zero. A complete empty list confirms no peers. `peers.detail` distinguishes complete, partial and unavailable results.
- Each connection has an opaque alias. `direction` records who initiated the connection. Compare `rx_bytes` and `tx_bytes` independently within one node, session and connection. The decimal strings preserve integer precision. Both counters can rise on the same connection.
- A rise from 12,000 to 15,000 received bytes produces 3,000 bytes of inward activity. If 250 ms elapsed, the mean rate was 12,000 bytes per second. Each dot summarizes activity over an interval. A missing counter or reset starts a quiet baseline.
- Direct public peer addresses without ports can reach the dashboard for local in-memory lookup. The server removes addresses from the browser view. Historical storage contains aggregates. Tor and I2P have no location or implied address family.
- Public origin checks are optional. A failed check says nothing conclusive about node connectivity. See [visualization settings](VISUALIZATION.md).

## Browser interface

Sign in over HTTPS on TCP 8443 by default. Each operation below requires the dashboard session. Send JSON for changes except for encrypted archives.

| Route | Purpose |
| --- | --- |
| `GET` or `PATCH /api/settings` | Simulation profile. Send changed fields only. |
| `GET` or `PATCH /api/live/settings` | Live profile. The corresponding change streams are `/api/events` and `/api/live/events`. |
| `GET /api/live?compact=1` | Default browser stream with a full roster followed by compact updates. |
| `GET /api/live` | Beta.1 compatibility stream with complete redacted views on each change. |
| `GET /api/nodes` | Registrations, health, fingerprint and database availability. |
| `POST /api/invite` | Supply `name` and `coin` (BTC, XMR or XRP) to obtain a short-lived code. |
| `POST /api/node` | Supply `id` and `action` (pause, resume, revoke or poll). For poll include `poll_ms`. Zero restores the global default. |
| `GET /api/history` | Provide `id` and `hours` (1, 24, 168 or 720) as query parameters for [minute summaries](DATABASE.md). |
| `POST /api/backup` or `POST /api/restore` | Multipart form with dashboard key, archive passphrase and optional history choice or encrypted archive. See [recovery](BACKUP.md). |

### Compact browser stream

The [hub](../backend/feed.go) and [browser decoder](../backend/feed.js) use server-sent events over the existing authenticated HTTPS connection. Each viewer keeps an independent position in the stream. The agent protocol is unchanged.

| Payload field | Meaning |
| --- | --- |
| `nodes` | Full ordered list, including an empty list. Starts a subscription and replaces it on membership changes. Reset the expected sequence number to 1. |
| `seq` | Increments by one for each subsequent event, including heartbeats. |
| `updates` | Per-node changes with `id`, `last_seen`, `sampled_at`, `effective_ms` and optional `counters`. |
| `counters` | Each entry is an array of peer index, received bytes, sent bytes, age in seconds and latency in milliseconds. Cumulative bytes remain decimal strings or null. Peer indexes apply only to the current node baseline. |
| `replace` | Full current rows for specific nodes, for example after a topology change, pause or metadata refresh. Replace the old row in place. |
| `reset` | IDs with a gap between measurements. Take a new baseline without animating that gap. |

The server builds counter changes from redacted reports only. If peer order, identity, network, location or direction changes, it sends a replacement row. The viewer keeps the latest state for all nodes. Missing optional arrays mean no changes of that kind. A malformed sequence or unusable peer reference causes a fresh subscription. An expired browser session requires sign-in again.

The hub batches closely spaced changes to about 30 events per second at most per compact connection, independent of agent sampling frequency. It keeps the latest change per node and a revision per viewer and node. It can replace an outdated row for a slow viewer without accumulating an unbounded queue.

### Display settings

`groupBy` accepts `none`, `coin`, `location` and `custom`. The maps `groups`, `nodeColors` and `hiddenNodes` use the collector ID for live nodes and a coin ticker for the simulator. The key stays stable when a node changes position in the directory. Updates merge at the individual key. Use an empty string to clear a label or color override, and false to restore map visibility. The server validates keys, types, label lengths and colors, rejects duplicate or unknown fields and accepts at most 128 KiB per patch.

A simulation preference update can look like this.

```json
{
  "groupBy": "custom",
  "groups": {"BTC": "Primary", "XMR": "Primary"},
  "nodeColors": {"BTC": "#529aff"},
  "hiddenNodes": {"XRP": true}
}
```

Search text and the selected node stay local to each viewer.
