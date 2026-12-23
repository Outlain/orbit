# Proposed collector protocol

**Status** — v0.2.0 hosts a simulation with synchronized settings. These rules describe future behavior. Snapshot format `1.0` is a draft data contract, independent of the application release number. No live endpoint is available.

## Connection and permissions

The collector opens an outbound secure WebSocket (WSS) to the dashboard. Mutual TLS authenticates both endpoints. Bind each certificate to its registered node ID, check revocation and reject messages that claim a different identity. Keep browser sessions separate. See [security design](SECURITY.md) for pairing and renewal.

The socket can carry messages both ways. An authenticated administrator can change the desired sampling interval for all nodes or override one node. The dashboard can also signal whether a view is active and request a full refresh. Accept only these narrowly defined controls, validate values locally, rate-limit requests and reject unknown fields. No message can specify commands, file paths, node API methods, credentials or arbitrary destinations.

## Reporting cycle

| Event | Collector and dashboard behavior |
| --- | --- |
| Connect or reconnect | Send a complete [snapshot](../shared/node-snapshot.schema.json). Seed counters quietly. The dashboard can serve new viewers from its current state. |
| Peer activity | Send only changed cumulative counters, new connections and explicit closures. A missing entry in a partial response does not imply a closure. |
| New block or validated ledger | Refresh recent history, newest first, up to 12 items. Check hashes as well as heights. Replace divergent history and animate each newly observed tip once. |
| Quiet interval | Send a heartbeat with collector health and the time of the last successful node sample. A working collector and a responsive node are separate states. |
| Lost continuity | Mark affected data stale, display its age, stop creating dots and request a new baseline. Never replay a backlog as a sudden burst. |
| Settings change | Confirm the applied interval. Keep desired and effective values distinct during backoff. Apply pending changes when a collector reconnects. |

Each proposed report envelope carries message type, node ID, session ID, increasing sequence number and UTC sample time. Keep transport fields outside the strict snapshot object. Start a new session when the collector or node restarts or counters lose continuity. Reject duplicate or out-of-order changes. On a gap, resynchronize from a snapshot. Replace state only after validation. The schema covers full payloads only. Envelope and change-message schemas still need definition and tests.

## Sampling targets

| Data | Interval |
| --- | --- |
| Active peer traffic | 250 ms by default. Allow 100, 250, 500, 1000 or 2000 ms after per-adapter performance testing. |
| Peer traffic with no active viewer | 5 seconds |
| Status, totals and optional mining | 5 to 15 seconds |
| Optional origin check | 10 minutes per enabled IP family |
| Directory measurement when needed | At most hourly |

Use one polling loop per node regardless of browser count. Avoid overlapping calls. Back off when a node is overloaded and report the effective interval. Bound queue and message sizes. If a consumer falls behind, replace obsolete updates with a fresh snapshot.

## Reading the snapshot

- Validate with JSON Schema Draft 2020-12 and format checking enabled. Independently validate addresses, field limits, coin and network, uniqueness of connection aliases, and agreement between complete lists and counts.
- `null` means unknown or unavailable. Zero indicates a measured zero. An empty complete peer list confirms no peers. `peers.detail` distinguishes complete, partial and unavailable results. Keep issue codes short and exclude raw errors.
- Use an opaque alias for each connection lifetime. Two connections to the same address have distinct aliases. Never expose a node’s internal peer identifiers.
- `direction` records who initiated the connection. Either side can send data afterward. Compare `rx_bytes` and `tx_bytes` independently within one node, session and connection. Encode cumulative bytes as decimal strings and subtract using exact integers.
- A rise from 12,000 to 15,000 received bytes produces 3,000 bytes of inward activity. If 250 ms elapsed, the mean rate was 12,000 bytes per second. Animate outward traffic independently. Each dot summarizes a sampling window. Exact packet times and message contents are unavailable.
- Use actual elapsed time for rates. On a decrease, missing counter, reconnect or initial observation, establish a new baseline without issuing a dot. Node totals must come from the application because closed peers disappear from live lists.

## Location privacy

Direct, public peer addresses may be sent without ports over the authenticated connection for an in-memory lookup against a local geographic database. Omit private addresses and hidden destinations. Never log raw addresses, store them in history, send them to third-party lookup services or include them in public fixtures. Send the browser only the alias and approximate location needed for display.

Public origin checks are optional. A failed check says nothing conclusive about node connectivity. Use the preferred family, the other family, a last known pin for up to 60 seconds by default, then the saved fallback. With no pin, retain connections in the list. Split view can draw each direct family from its own pin.

Tor and I2P always carry a null address. Use the selected origin as a visual anchor, with the priority pin as default. Boats, islands and satellites have no geographic meaning. Never infer an exit country or underlying IP family. For direct peers, fall back from city to approximate country and then to **Unlocated**. Keep observed private-network traffic visible even if both public address checks fail.
