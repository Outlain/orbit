# Prepare a node for Orbit

**v0.2.0 needs one dashboard and zero collectors.** [Install the Go dashboard](INSTALLATION.md) once, open it on two devices and change a display setting to check synchronization. The coins, peers, locations and traffic are simulated. Changing the polling interval only changes the simulation. No Go installation, pairing code, firewall change or Orbit container is needed on any node VM.

A **node** runs the cryptocurrency software. A **collector** is the planned small Go service that reads that software's statistics. Installing a collector will require a later release. The remaining checks are optional and can help you prepare existing Linux machines.

## 1. Choose where each component belongs

| Machine | What to run today | Plan for live monitoring |
| --- | --- | --- |
| Dashboard VM | One Orbit dashboard with persistent storage | Receive reports from all paired collectors |
| Bitcoin VM | Bitcoin Core | One collector for this Bitcoin instance |
| Monero VM | Monero daemon, optionally XMRig and P2Pool | One collector for this daemon and its configured local mining sources |
| XRP Ledger VM | XRP Ledger server | One collector for this server |
| Separate Tor or I2P router | Existing router software | No Orbit service |
| Phone or computer | Browser pointed at the same dashboard | Continue using the same dashboard |

For a new node, follow the upstream instructions for [Bitcoin Core](https://bitcoincore.org/en/download/), [Monero on Linux](https://docs.getmonero.org/running-node/monerod-systemd/) or [XRP Ledger](https://xrpl.org/docs/infrastructure/installation). Those projects distribute and maintain their own software. You can try Orbit without downloading a blockchain.

## 2. Identify the running program

On each **node VM**, run the following in a terminal. The first command shows the operating system and CPU architecture. The second filters running program names without displaying their arguments.

```sh
uname -sm
ps -e -o comm= | grep -Ex 'bitcoind|bitcoin-qt|monerod|xmrig|p2pool|xrpld|rippled'
```

An empty result can mean a stopped service, a different program name or limited process visibility. For Docker, use the existing container console or run `docker ps --format '{{.Names}}'` if you already have Docker access. Run the relevant check below inside the node container if that is where the client tools live.

## 3. Check one node locally

Use an account already authorized to query the node. These examples assume the client is configured for the local instance and its network. If you have multiple instances, use the configuration you normally use for each one. Keep all output private. Never publish configuration files, authentication cookies, peer lists or complete status reports.

### Bitcoin Core

```sh
bitcoin-cli getblockcount
bitcoin-cli getconnectioncount
```

Expect two numbers, the latest local block height and the current connection count. A count of zero is a valid response. If authentication fails, check the selected network, data directory and account. Bitcoin Core can generate a temporary login file called a [cookie](https://github.com/bitcoin/bitcoin/blob/master/doc/JSON-RPC-interface.md). Keep it on the node and leave its permissions intact.

### Monero

```sh
monerod status
```

If you already have the running daemon's interactive console open, enter `status` there. Check the [reported height, sync progress and connection counts](https://docs.getmonero.org/interacting/monerod-reference/). A restricted interface can withhold peer details. Keep restrictions in place.

XMRig is a miner and P2Pool coordinates pooled mining. Both are optional. If you use either, check its own local status separately. The Monero daemon's built-in mining status cannot establish whether a separate miner is working.

### XRP Ledger

```sh
xrpld server_info
```

For installations before the [executable rename in version 3.2.0](https://xrpl.org/blog/2026/xrpld-3.2.0), use `rippled server_info`. Inspect [`server_state`, `peers` and `validated_ledger.seq`](https://xrpl.org/docs/references/http-websocket-apis/public-api-methods/server-info-methods/server_info). The last field is the sequence number of the latest validated ledger. It may be absent while the server is catching up. The separate [`peers` command](https://xrpl.org/docs/references/http-websocket-apis/admin-api-methods/peer-management-methods/peers) requires administrator access. The count from `server_info` is enough for this check.

**Stop here for v0.2.0.** Successful checks confirm that the local clients can read their own nodes. The dashboard will still show sample data.

## Planned collector installation

The [roadmap](ROADMAP.md) targets registration in v0.3.0, followed by Bitcoin Core, Monero and XRP Ledger adapters in separate releases. Registration alone will not enable a coin. The following describes the intended workflow, pending implementation and testing.

1. **On the dashboard**, create a single-use invitation for one node. Get the server certificate fingerprint, a short identifier for verifying the server, from a trusted console.
2. **On that node VM**, install the collector release supporting the coin and CPU architecture. Confirm the detected application or select it manually. Choose the node's local monitoring interface. Keep credentials local and grant only the reads needed for that adapter.
3. **Pair the two** by verifying the fingerprint before entering the invitation. The collector will create its private key locally. It will initiate an encrypted WebSocket to the dashboard. Mutual TLS means each side proves its identity to the other with a certificate.
4. **Verify live readings** against the local check above. Confirm the coin, network, height or validated ledger and peer count. Check that the dashboard identifies missing data and stops animating new traffic if reports stop.
5. **Repeat for each instance** with a fresh invitation and identity. Two nodes of the same coin need distinct identities, even on one VM. Revoke a retired collector before reusing its machine.

## What to check if readings differ

- **Connection refused or access denied locally.** Check that the service is running and that the client uses the correct account, configuration and container. Keep the node's management interface private. Opening a router port will not fix local authentication.
- **Peer count available but no traffic dots.** The planned collector needs successive byte counts for the same connection. A total peer count alone cannot show traffic direction. An inbound connection can carry data both ways. Other VM traffic, such as system updates, is outside the node's counters.
- **Tor or I2P has no country.** These networks hide destinations. Orbit uses a symbolic marker when the application identifies the network. The selected origin is a drawing anchor. It does not identify which internet connection a separate router used. Ordinary peers with no reliable country appear under **Unlocated**.

See the [adapter mappings](COLLECTOR.md), [reporting protocol](PROTOCOL.md) and [pairing and renewal design](SECURITY.md) for implementation details.
