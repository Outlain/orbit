# Go dashboard

Run from the repository root with Go 1.26 and a current security patch. Use a private, writable data directory. Go retrieves dependencies on the first build. The frontend directory must stay alongside the checkout.

```sh
go mod download
go mod verify
go build -o bin/orbit ./backend
go build -o bin/orbit-agent ./collector/cmd/orbit-agent
./bin/orbit
```

Open [the dashboard](https://localhost:8443/) and verify the SHA-256 certificate fingerprint printed at startup. In a second terminal in the same directory, run `./bin/orbit key` to read the private sign-in key. Stop the foreground server with Ctrl+C. See [installation](../docs/INSTALLATION.md) for running as a persistent container.

| Variable | Native default | Purpose |
| --- | --- | --- |
| `ORBIT_LISTEN` | `localhost:8443` | Local address and port for HTTPS |
| `ORBIT_COLLECTOR_LISTEN` | `localhost:8444` | Pairing, renewal and mutually authenticated streams |
| `ORBIT_GEO_DB` | Empty | Optional local City or Country MMDB path |
| `ORBIT_DATA` | `data` | Owner-only directory for persistent state. Use the same path for CLI commands. |
| `ORBIT_HOSTS` | Empty | Comma-separated certificate names. Generated certificates also include localhost. |
| `ORBIT_TLS_CERT`, `ORBIT_TLS_KEY` | Empty | Supply both PEM paths to use your own HTTPS identity. |

## Browser protocol

- `GET /` shows the login page or the dashboard with an initial settings snapshot. Once a collector is registered, the bare root redirects to `/live`. Use `/?simulation=1` for Simulation. Public static assets contain no runtime state. `GET /healthz` returns 204 while the server is available.
- `POST /login` takes a form field named `key`. The server sets a secure session cookie. `POST /logout` revokes the current session.
- Authenticated `GET /api/settings` returns a JSON object with `revision` and `settings`. An empty settings object uses the defaults in [app.js](../frontend/app.js).
- Authenticated `PATCH /api/settings` accepts a JSON object of changed fields, up to 128 KiB. For example, `{"palette":{"XMR":"#ac83ff"},"dotSpeed":2}` preserves other coin colors. See [the allowlist](settings.go). Unknown, duplicated and invalid fields reject the entire update.
- Authenticated `GET /api/events` sends the current snapshot on connection and new snapshots after commits over a persistent HTTPS stream. Reconnects receive the latest state. The browser ignores older revisions. One dashboard process serves all devices. Edits to different fields combine. The last committed edit to the same field wins.

Live preferences use the same contract with `/api/live/settings` and `/api/live/events`. Authenticated pages load [sync.js](sync.js) and [admin.js](admin.js). The live page also loads [live.js](live.js) for the redacted HTTPS stream at `/api/live?compact=1`. The dashboard loads [feed.js](feed.js) to apply compact changes after the initial roster. Full snapshots remain available at the original endpoint. The [protocol guide](../docs/PROTOCOL.md) covers the separate collector listener and administration endpoints.

Simulated activity stays in the browser. The agent only reads the local monitoring endpoints defined in its private configuration. See [the agent guide](../collector/README.md) and [integration tests](../docs/TESTING.md).

## Tests and local image

Run these commands from the repository root. The JavaScript tests require Node.js 22 or later. The smoke check uses Docker, curl, cmp, awk and getent on Linux.

```sh
go test -race ./...
go vet ./...
node --test tests/*.test.mjs
docker build --pull -t orbit:local -f deploy/Dockerfile .
sh deploy/smoke.sh orbit:local
```

With Python Playwright and Google Chrome or Chromium installed, run `ORBIT_BROWSER_TEST=1 sh deploy/smoke.sh orbit:local`. This creates a disposable container and two isolated browser contexts. It tests login, two-way changes, reloads and navigation, then checks the stored preferences across a container restart. The script ignores the disposable certificate only for this loopback test.

To run the local image with [Compose](../deploy/compose.yaml), set `ORBIT_IMAGE=orbit:local` in your private Compose environment and use `docker compose up -d --pull never`. Use a separate volume for development.
