# Orbit architecture

**v0.2.0 ships one Go HTTPS dashboard with a built-in simulation.** The server handles sign-in and stores one shared profile in SQLite. A signed-in browser sends only the changed preference fields. After a successful commit, the server sends the new settings to all open sessions through an HTTPS event stream. No periodic settings poll is needed. See [the browser protocol](../backend/README.md).

The same frontend runs standalone from a file or static server, where preferences use local browser storage. Both paths generate synthetic peers, block updates and traffic in the browser. The hosted database contains a dedicated simulation settings table. There is no live data path or fallback to synthetic readings.

## Planned live system

The goal is to keep node access local to each machine and give operators one dashboard. The following components describe future work.

| Component | Responsibility |
| --- | --- |
| Go collector | Run as a service on a node host. Detect the node application or ask the installer to select one. Use the application's own local monitoring interface. |
| Node adapters | Translate Bitcoin Core, Monero and XRP Ledger data into a common report. Report capability gaps explicitly. Optional mining integrations supply their own status and timestamps. |
| Go dashboard | Serve the frontend, authenticate users and collectors, combine reports and look up approximate peer locations locally. Run in one container with persistent storage. |
| SQLite | Store configuration, collector registrations, shared display preferences and 30 days of minute summaries. |
| Browser | Display the combined network or one node. Use the same visualization for the simulator and live data, with an explicit mode indicator. |

A unique node identifier distinguishes instances of the same software. A reconnect or a change of network address should preserve the node's identity. A restart can reset traffic counters, so reports also identify the session and individual peer connections.

## How a moving dot gets to the screen

1. A collector asks the node for the number of bytes each peer connection has sent and received.
2. It compares successive readings from the same session and connection. The first reading establishes a baseline. Each direction can change independently, even on a connection initiated by the other side.
3. The collector opens an authenticated, encrypted WebSocket to the dashboard. It sends a full report on connection, then compact updates for changed traffic and state. A heartbeat lets the dashboard distinguish a quiet node from a lost connection.
4. The dashboard shares the current state with every authorized viewer. The browser animates measured changes between samples. A dot can represent multiple packets. Software updates and other applications on the host are outside the node's counters.

On a lost connection, the dashboard should show the age of the last report and stop new dots. After a counter reset or a gap, establish a fresh baseline. Never fill gaps in live data with simulation activity.

## Sampling and load

| Data | Proposed cadence |
| --- | --- |
| Peer traffic while visible | 250 ms by default, with a per-node override |
| Peer traffic without viewers | 5 seconds |
| Health and optional mining status | Every 5–15 seconds |
| Recent blocks and ledgers | When the tip changes, with backfill for gaps |
| Summaries for storage | Once per minute per node |

Share one sampling loop per node across all browsers. The dashboard stores the requested interval and the collector acknowledges the effective interval. Skip overlapping calls and slow down if the node is busy. Benchmark each adapter under load before enabling its fastest presets.

## Locations and privacy

A node's preferred location can fall back to another address family, a recent known position or a configured location. A failed location lookup says nothing about connectivity. Split mode can show both families when their positions differ.

For ordinary peers, use an approximate city or a country marker when only the country is known. List unlocated peers in Connections. Tor and I2P icons are symbolic. Never infer a hidden destination or the underlying transport from the icon. No additional collector on an anonymity router is required for this design.

See [Security](SECURITY.md), [Storage](DATABASE.md) and [Backup and restore](BACKUP.md) for the planned boundaries.
