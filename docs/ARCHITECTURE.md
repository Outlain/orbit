# How Orbit works

A single dashboard process handles browser sessions, collector identities, monitoring reports, geolocation, settings and minute summaries. Install one agent per node instance. Multiple instances of the same coin can share a host when their configurations and identities are separate.

```mermaid
flowchart TD
    BTC["Bitcoin Core"] --> A["Bitcoin agent"]
    XMR["Monero and optional miners"] --> B["Monero agent"]
    XRP["XRP Ledger"] --> C["XRP agent"]
    A -->|Mutual TLS| H["Orbit dashboard"]
    B -->|Mutual TLS| H
    C -->|Mutual TLS| H
    H --> S[("SQLite")]
    H -->|HTTPS| D["Signed-in browsers"]
    G["Local MMDB"] --> H
```

Arrows show the flow of readings. The agents start connections to both their local node and the dashboard. Browsers initiate their HTTPS connections to the dashboard. No Orbit process is required on a separate Tor or I2P router.

## How a dot reaches the screen

1. An agent samples the node application's peer counters. Only that application's connections contribute traffic. A connection can send and receive data regardless of which side opened it.
2. On a mutually authenticated WebSocket, the agent sends a full report, then peer changes or refreshed snapshots. The dashboard checks each message against the authenticated identity, sequence and [snapshot contract](PROTOCOL.md).
3. The server uses an optional local City or Country MMDB to estimate ordinary peer locations and removes raw addresses before producing the browser view. Tor and I2P are symbolic. A failed location lookup and a disconnected node are different states.
4. Signed-in viewers receive current state over an HTTPS event stream. The browser subtracts cumulative counters using exact integers. Each direction with an increase can generate a moving dot. A new connection or reset establishes a quiet baseline. Packet timing and contents are unavailable.
5. The server records [one aggregate per active node per minute](DATABASE.md). It keeps the latest reports in memory. An unavailable collector or daemon stops the animations and shows the last known state. A new server process waits for new reports.

## Sampling and load

| Data | Cadence |
| --- | --- |
| Peer traffic with a live viewer | 250 ms by default, configurable globally or per collector |
| Peer traffic without live viewers | 5 seconds |
| Chain, history, status and optional mining | About every 5 seconds, subject to polling and response time |
| Optional origin check | At startup and every 10 minutes per enabled address family |
| Optional XRP data directory scan | At most hourly |
| Storage | One transaction at a UTC minute boundary |

Only one sampling loop runs per collector, regardless of browser count. The collector reports its effective interval and slows down after expensive calls. The browser starts from a complete redacted roster. It then receives [compact changes](PROTOCOL.md#compact-browser-stream) with updated counters or affected rows. A slow connection can skip intermediate readings. Orbit resets the affected animation baseline on gaps. Each additional viewer still costs bandwidth. Test on your own deployment before choosing the fastest interval.

Hiding nodes filters the combined visualization. The dashboard continues receiving their readings, keeping history and updating their cards. A hidden node can be opened immediately. Use Pause in Manage if you intend to stop a collector from reporting.

## Modes and storage

The two hosted modes have separate settings rows. Live mode has no example nodes and makes no simulated progress. The offline frontend runs independently with synthetic data and browser storage. Settings are available in [Visualization](VISUALIZATION.md). Browser and agent trust are separate. See [Security](SECURITY.md) and [Recovery](BACKUP.md).
