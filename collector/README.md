# Orbit collector

The `orbit-agent` executable runs once per local cryptocurrency application. It has no inbound listener. It reads an allowlisted set of local RPCs and opens an outbound encrypted WebSocket to the dashboard. The executable contains Bitcoin Core, Monero, XMRig, P2Pool and XRP Ledger support.

- [Install and pair each VM](../docs/NODE-SETUP.md)
- [Agent CLI and file permissions](../install/README.md)
- [Data sources and limits](../docs/COLLECTOR.md)
- [Transport](../docs/PROTOCOL.md)

## Build from source

From the repository root using a current Go 1.26 toolchain, run the following.

```sh
go mod download
go mod verify
go test -race ./collector/...
CGO_ENABLED=0 go build -mod=readonly -trimpath -o bin/orbit-agent ./collector/cmd/orbit-agent
```

The optional integration test runs the compiled dashboard and three independent collector processes against temporary local RPC servers. It checks pairing, subscription, redaction, changing counters, a per-node polling override and revocation. No actual node, public IP lookup or blockchain download is used.

```sh
CGO_ENABLED=0 go build -mod=readonly -trimpath -o bin/orbit ./backend
ORBIT_TEST_SERVER="$PWD/bin/orbit" ORBIT_TEST_AGENT="$PWD/bin/orbit-agent" go test -count=1 -v ./integration
```

Only the tests with the binary paths set exercise the running executables. Full live compatibility and performance depend on the daemon versions and permissions. Always check new installations against the node's own readings.
