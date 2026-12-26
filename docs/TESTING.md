# Testing Orbit v1.0.0-beta.3

The dashboard update passed 16 JavaScript tests, Go tests with the race detector across five packages and Go static analysis. Browser checks exercised the standalone simulation and a disposable dashboard, including settings shared between desktop and phone layouts.

In Chromium, the overview and all three node pages were checked in both globe and flat map modes at three viewport widths. The narrowest was 320 CSS pixels. Checks covered high-density rendering, navigation and horizontal overflow. These were emulated screen sizes. Device-specific battery use and physical phone performance remain unmeasured.

A local upgrade from the beta.2 Linux binary preserved both settings profiles and their revisions, the sign-in key, the browser certificate and the collector certificate authority. Signing in again after restart worked. The upgrade test used disposable data and no real nodes.

See [Actions](https://github.com/Outlain/orbit/actions) for the container, publishing and download checks on each commit.

## Earlier beta.2 checks

This beta was exercised on Linux AMD64 with disposable databases, certificates and node data. Real-daemon trials used isolated test networks. No personal node configuration or production data is part of the repository.

### Beta.2 release candidate

| Area | Result |
| --- | --- |
| Go | 35 top-level tests across five packages passed with the race detector, optional process and database checks enabled. Static analysis passed. |
| Frontend | 15 JavaScript tests passed. Headless Chromium exercised desktop and phone layouts in independent sessions, two-way settings, navigation, live report fixtures, administration and encrypted download. |
| Local daemons | Bitcoin Core 31.1.0 in regtest, Monero 0.18.5.5-release offline with and without Digest authentication, and XRP Ledger 3.5.0 in standalone mode returned valid snapshots. |
| Upgrade | Three beta.1 agents connected to isolated daemons reconnected after a dashboard-only upgrade. Key, browser certificate, both settings profiles and stored minute summaries matched. A fresh beta.2 installation restored a beta.1 encrypted export with all three collectors paused. |
| Live browser | Chromium received updates from the connected system. After searching, grouping, recoloring and hiding Bitcoin on the overview, its individual page still received updated reports. |
| Organization | Desktop and phone tests used 1, 2 and 24 synthetic nodes. Distinct Bitcoin overrides survived overlapping edits, reload and reordering. A separate narrow-screen check used 256 synthetic rows and verified search, Enter navigation and group visibility. |
| Large rosters | Server tests used 256 synthetic registrations for event sequencing, slow-reader recovery and revocation. Separate tests checked full-size preference updates and settings persistence across restarts. These are functional tests. Real simultaneous throughput with 256 active collectors remains unmeasured. |
| Traffic | Two Bitcoin regtest nodes communicated locally. The same incoming connection had both received and sent bytes. The browser decoder handled exact decimal counters above the JavaScript safe integer range, resets and sequence gaps. |
| Security and recovery | Tests included pairing, certificate renewal and revocation, session expiry on restart, redaction, invalid changes and counter resets. Encrypted restoration recovered both profiles, collector records and history. Tests rejected a wrong passphrase, a damaged archive and an attempt to restore over existing data. |
| Packaging | Go built static Linux AMD64 and ARM64 dashboard and agent binaries. The [release workflow](../.github/workflows/release.yml) checks the container, anonymous image pull, release downloads and checksums. Consult [Actions](https://github.com/Outlain/orbit/actions) for the result on a particular commit. |

## Browser bandwidth comparison from beta.2

Two simultaneous authenticated readers received the same three native agents' reports during a 12-second local run. Each agent read 128 synthetic peer connections with changing counters in both directions. Bitcoin requested a 500 ms interval, Monero and XRP requested 250 ms. Measurements include the initial full roster and server-sent event framing. They exclude TLS and network overhead.

| Browser stream | Application data per second | Events |
| --- | ---: | ---: |
| Full roster on each change | 607.4 KiB | 119 |
| Compact changes | 45.9 KiB | 116 |

This run transferred **92.4% fewer bytes** with compact updates. Savings depend on peer churn, the number of nodes, counter activity, refreshes and viewer speed. The result measures dashboard-to-browser traffic only. It does not predict daemon load or mainnet performance. Start at 250 ms, check the actual interval and node responsiveness and slow down if needed.

## Reproduce the automated checks

Use a disposable checkout, Go 1.26 with a current patch, Node.js 22 or later, and a C compiler for the race detector. Run at the repository root. The binary integration test uses a local fixture server, temporary credentials and loopback ports.

```sh
go mod download
go mod verify
mkdir -p bin
go build -race -o bin/orbit ./backend
go build -race -o bin/orbit-agent ./collector/cmd/orbit-agent
export ORBIT_TEST_SERVER="$PWD/bin/orbit"
export ORBIT_TEST_AGENT="$PWD/bin/orbit-agent"
go test -race -count=1 -cover -v -timeout 180s ./...
go vet ./...
node --test tests/*.test.mjs
sh -n install/install.sh
```

To enable optional real-daemon tests, set `ORBIT_TEST_BITCOIND`, `ORBIT_TEST_MONEROD` and `ORBIT_TEST_XRPLD` to absolute paths of trusted, verified executables before running the tests. To enable the local geolocation test, point `ORBIT_TEST_MMDB` to MaxMind's `GeoIP2-City-Test.mmdb` synthetic test database. Omitted inputs skip those cases. Use an isolated environment with no running services on the test daemons' default ports. The connected upgrade and 256-row browser checks were separate manual integration trials.

To repeat the [bandwidth comparison](../integration/bandwidth_test.go) without race instrumentation, build the release binaries on the test host. The extra integration trial compares the old and new feeds concurrently and rejects incomplete streams.

```sh
mkdir -p bin
CGO_ENABLED=0 go build -trimpath -o bin/orbit ./backend
CGO_ENABLED=0 go build -trimpath -o bin/orbit-agent ./collector/cmd/orbit-agent
export ORBIT_TEST_SERVER="$PWD/bin/orbit"
export ORBIT_TEST_AGENT="$PWD/bin/orbit-agent"
ORBIT_TEST_BANDWIDTH=1 go test -count=1 -v ./integration
```

For the container and browser checks, use [the developer instructions](../backend/README.md). The smoke script creates a disposable volume, exercises both listeners, compares bundled assets, checks settings across restart and deletes the test container and volume.

## Before trusting a deployment

- Confirm the dashboard certificate, collector CA fingerprint and private-network firewall rules. Compare node versions, heights and peer counts with each local application.
- Change a live setting on a second device. Stop and start one test collector. Confirm the affected node goes offline, returns without a false traffic burst and resumes recording history after a minute.
- Test an encrypted backup on a separate, isolated installation. Verify the roster before resuming any restored identity.
- Monitor RPC load and disk usage on your actual system. Pay particular attention during initial synchronization.

## Limits

The release trials did not exercise public mainnet traffic, arbitrary host firewall policies, physical ARM64 hardware, a full privileged install on every supported distribution, live miners, or real Tor and I2P routes. Mining and anonymous-network cases used controlled fixtures. The 30-day cutoff and renewal paths were tested with controlled state and dates. A month of continuous operation and long-term certificate aging still need observation. These checks do not constitute an independent security audit.
