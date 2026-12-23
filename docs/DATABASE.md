# Storage and retention

The dashboard uses one SQLite database in its persistent volume. Run one dashboard per volume and keep the active database on local storage. Do not mount a blockchain directory into the dashboard.

| Item | Location or table | Lifetime |
| --- | --- | --- |
| Browser sign-in key and generated HTTPS key pair | `dashboard.key` and `https.pem` | Until rotation, renewal or replacement |
| Browser sessions and invitations | Memory | Session expiry, successful use of an invitation or restart |
| Collector signing authority | `issuer` in `orbit.db` | Lifetime of the installation, sensitive private material |
| Node name, coin, identity, status, polling override | `collectors` | Persistent, including revocations |
| Display and sampling preferences, grouping, per-node colors and map visibility | `simulation_settings` and `live_settings` | Until changed |
| Peer details and connection counters | Memory | Active session or last known dashboard state |
| Aggregated statistics | `minutes` | Rolling 30 days |

## Reading the chart

Open **Manage → History**. Pick a collector and a period. Orbit stores each minute that has a fresh reading. The newest incomplete minute can be lost when the service stops. Gaps are meaningful. A zero is observed inactivity. A missing value means no reliable measurement.

- Traffic uses application-wide counters where available, including bytes for connections that closed between readings. Otherwise it sums observed changes for comparable peer connections. A partial peer list may undercount traffic.
- Each summary includes covered seconds, peer count, available counts by network, synchronization state, height and available pool size or XMRig hash rate. Network counts reflect only visible peer entries. A missing detailed list can have a nonzero overall count.
- A session change, long gap, new peer or lower counter starts a new baseline. A sample after a restart cannot replay traffic from the previous process.
- The history endpoint groups longer periods into at most roughly 720 buckets. Byte totals add together. Other fields show the last sample in each bucket. The rate plot divides bytes by covered time.
- The dashboard deletes expired rows at minute boundaries and SQLite can reuse free pages. The file may retain its high-water size. Deleting database rows does not alter exported archives.

Three active nodes yield up to 129,600 rows in 30 days. At an illustrative 1 KiB per indexed row, that is about 127 MiB. Actual sizes and physical SSD writes depend on row contents, indexes and storage configuration. The 250 ms animation interval does not cause four database writes per second.

No table stores the full peer list, raw addresses, packet contents, wallet credentials or agent private keys. Configuration and the private issuer still make the volume sensitive. Keep the whole volume protected. See [Backup and restore](BACKUP.md).
