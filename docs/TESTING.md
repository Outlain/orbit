# Testing Orbit v1.0.0-beta.1

This beta was exercised on Linux AMD64 with disposable databases, certificates and node data. Real-daemon trials used isolated test networks. No personal node configuration or production data is part of the repository.

## Evidence from the release candidate

| Area | Result |
| --- | --- |
| Go | 30 top-level tests across five packages passed with the race detector, optional process and database checks enabled. Static analysis passed. |
| Frontend | 12 JavaScript tests passed. Headless Chromium exercised desktop and phone layouts in independent sessions, two-way settings, navigation, live report fixtures, administration and encrypted download. |
| Local daemons | Bitcoin Core 31.1.0 in regtest, Monero 0.18.5.5-release offline with and without Digest authentication, and XRP Ledger 3.5.0 in standalone mode returned valid snapshots. |
| Connected system | Three native agents were paired with one dashboard. A 63-second run produced 761 live updates. All three kept matching minute summaries after restart and reconnected. One older XRP ledger became unavailable in the daemon. Orbit reported partial history and retained the current height. |
| Traffic | Two connected Bitcoin regtest nodes produced 240 valid samples at a requested 250 ms, with 120 per side. The same incoming connection had both received and sent bytes. |
| Security and recovery | Tests included pairing, certificate renewal and revocation, session expiry on restart, redaction, invalid changes and counter resets. Encrypted restoration recovered both profiles, collector records and history. Tests rejected a wrong passphrase, a damaged archive and an attempt to restore over existing data. |
| Packaging | Go built static Linux AMD64 and ARM64 dashboard and agent binaries. The [release workflow](../.github/workflows/release.yml) checks the container, anonymous image pull, release downloads and checksums. Consult [Actions](https://github.com/Outlain/orbit/actions) for the result on a particular commit. |

The two Bitcoin adapter loops averaged about 3.8 and 4.4 ms per reading after warm-up, excluding validation. The maximums were about 86 and 80 ms. Each node had one local peer. This small test does not establish a safe sampling rate on a busy mainnet node. Start at 250 ms, check the actual interval and node responsiveness and slow down if needed.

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

To enable optional real-daemon tests, set `ORBIT_TEST_BITCOIND`, `ORBIT_TEST_MONEROD` and `ORBIT_TEST_XRPLD` to absolute paths of trusted, verified executables before running the tests. To enable the local geolocation test, point `ORBIT_TEST_MMDB` to MaxMind's `GeoIP2-City-Test.mmdb` synthetic test database. Omitted inputs skip those cases. Use an isolated environment with no running services on the test daemons' default ports. The connected three-agent run and the two-peer timing trial described above were separate manual integration checks.

For the container and browser checks, use [the developer instructions](../backend/README.md). The smoke script creates a disposable volume, exercises both listeners, compares bundled assets, checks settings across restart and deletes the test container and volume.

## Before trusting a deployment

- Confirm the dashboard certificate, collector CA fingerprint and private-network firewall rules. Compare node versions, heights and peer counts with each local application.
- Change a live setting on a second device. Stop and start one test collector. Confirm the affected node goes offline, returns without a false traffic burst and resumes recording history after a minute.
- Test an encrypted backup on a separate, isolated installation. Verify the roster before resuming any restored identity.
- Monitor RPC load and disk usage on your actual system. Pay particular attention during initial synchronization.

## Limits

The release trials did not exercise public mainnet traffic, arbitrary host firewall policies, physical ARM64 hardware, a full privileged install on every supported distribution, live miners, or real Tor and I2P routes. Mining and anonymous-network cases used controlled fixtures. The 30-day cutoff and renewal paths were tested with controlled state and dates. A month of continuous operation and long-term certificate aging still need observation. These checks do not constitute an independent security audit.
