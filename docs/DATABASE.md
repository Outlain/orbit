# Storage and retention

**v0.2.0 stores shared settings on the Go dashboard.** The persistent directory contains `orbit.db`, `dashboard.key` and, with generated HTTPS, `https.pem`. Protect the entire directory. The key and certificate bundle contain plaintext secrets. Use one dashboard per local volume.

SQLite holds one row in `simulation_settings` with the current JSON preferences and a revision number. The server validates edits, merges nested settings, skips unchanged values and updates both columns together. It publishes only committed changes. Animated dots, polling and generated blocks produce no ongoing database writes. Sessions live in memory. Restarting requires sign-in again.

The standalone frontend stores preferences only in the current browser where available. Loading either version starts a fresh traffic simulation. No history is collected yet.

## Planned storage model

The Go dashboard will own one SQLite database in a persistent local volume. Keep the active database on local storage. A mounted backup destination can hold finished encrypted archives. SQLite's [write-ahead log](https://www.sqlite.org/wal.html) requires local coordination between processes.

| Data | Lifetime | Examples |
| --- | --- | --- |
| Configuration | Until changed or removed | Node IDs, display names, location policy, global sampling interval and node overrides |
| Display preferences | Until changed or removed | Colors, globe or flat map, Tor and I2P style, dot size and speed, rotation settings shared across devices |
| Identity records | Managed separately from statistics | Account records, collector registrations, certificate status and revocations |
| Live state | Memory only | Current peer aliases, route information, last counters and sample time |
| History | Rolling 30 days by default | One summary per node per minute |

Keep certificate signing keys in protected service storage. The database should never need node passwords, wallet data or the collectors' private keys.

## Minute summaries

Group readings by node ID and minute in UTC. Batch all nodes into one short transaction each minute. Use the node ID and minute as a unique key so a retry cannot create a duplicate record.

- Record bytes sent and received, observed rates, connection counts by network, synchronization status and chain height where supported.
- Include optional software-specific readings only when available, such as mining hashrate or mempool size.
- Preserve missing values and coverage gaps. A confirmed zero, an unknown value and a stale reading have different meanings.
- Use elapsed sample time for rates. Discard discontinuous counter differences after a restart. Connections that disappear between samples may leave gaps in observed traffic.
- Exclude peer addresses, per-packet data and raw reports from history and routine logs.

Three continuously monitored nodes would produce 129,600 rows in 30 days. At an illustrative 1 KiB per indexed row, that is about 127 MiB before temporary files and other tables. Physical writes depend on the storage stack. This estimate is a planning example.

## Retention and upgrades

Remove expired summaries in small batches and reuse freed space. The history limit applies only to the live database. Exported backups need their own retention policy. Record a schema version and test upgrades against a disposable copy before replacing a live database. See [Backup and restore](BACKUP.md).
