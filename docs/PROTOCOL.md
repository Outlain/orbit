# Orbit monitoring protocol

This page describes the v1.0.0-beta.1 implementation. The [snapshot schema](../shared/node-snapshot.schema.json) has its own format version. See [the adapter reference](COLLECTOR.md) for what each daemon supplies.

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
| `GET /api/live` | Server-sent events with complete, redacted current views. Slow clients can skip intermediate states. |
| `GET /api/nodes` | Registrations, health, fingerprint and database availability. |
| `POST /api/invite` | Supply `name` and `coin` (BTC, XMR or XRP) to obtain a short-lived code. |
| `POST /api/node` | Supply `id` and `action` (pause, resume, revoke or poll). For poll include `poll_ms`. Zero restores the global default. |
| `GET /api/history` | Provide `id` and `hours` (1, 24, 168 or 720) as query parameters for [minute summaries](DATABASE.md). |
| `POST /api/backup` or `POST /api/restore` | Multipart form with dashboard key, archive passphrase and optional history choice or encrypted archive. See [recovery](BACKUP.md). |
