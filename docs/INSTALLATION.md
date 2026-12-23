# Run Orbit v0.1.0

This release is a browser simulation. The container runs a static HTTP server. The simulation needs no persistent volume or node access. It does not provide sign-in or TLS. Keep it on your own machine. No public domain, inbound router rule or real node credentials are needed.

## Run without Docker

Download and extract the [source archive](https://github.com/Outlain/orbit/archive/refs/heads/main.zip) or use Git.

```sh
git clone https://github.com/Outlain/orbit.git
cd orbit
```

Open `frontend/index.html` directly or start a local server with Python 3 from the repository root.

```sh
python3 -m http.server 8080 --bind localhost --directory frontend
```

Visit [the dashboard](http://localhost:8080/). Stop with Ctrl+C. A browser may limit storage for files opened directly. Keep the same hostname and port to reuse local preferences.

## Docker Compose with a local build

The commands below assume Linux with Docker Engine, the Compose plugin and `getent`. Run them from the repository root. The bind variable selects a local IPv4 loopback address. Compose stops if the variable is missing. In a new shell, set it again before using Compose.

```sh
export ORBIT_BIND="$(getent ahostsv4 localhost | awk 'NR==1 {print $1}')"
docker compose -f deploy/compose.yaml up -d --build
docker compose -f deploy/compose.yaml ps
```

Open [Orbit](http://localhost:8080/). To use a different local port, set `ORBIT_PORT` before starting the service and adjust the browser URL. Stop and remove the container with the following command.

```sh
docker compose -f deploy/compose.yaml down
```

## Prebuilt image

The release target is [GitHub Container Registry](https://github.com/Outlain/orbit/pkgs/container/orbit). Check that the selected version is listed and public before pulling. If the package is unavailable, the source build above works without registry credentials for Orbit.

```sh
export ORBIT_BIND="$(getent ahostsv4 localhost | awk 'NR==1 {print $1}')"
docker pull ghcr.io/outlain/orbit:v0.1.0
docker run --rm --name orbit --read-only --tmpfs /tmp:rw,noexec,nosuid,size=16m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges:true \
  -p "${ORBIT_BIND:?Missing loopback address}:8080:8080" ghcr.io/outlain/orbit:v0.1.0
```

Leave this terminal open while using the dashboard. Stop with Ctrl+C. Use an explicit version tag for reproducible upgrades. Keep an earlier image tag available for rollback.

## Verification

1. Open **All nodes**. Confirm that the Simulation control and three sample node cards appear.
2. Select a single node and replay validation. Switch between the globe and map. Test the Tor and I2P markers on Bitcoin or Monero.
3. Refresh and verify that the display preferences persist if browser storage is enabled.

For development, run the dependency-free JavaScript tests with Node.js 22 or later. The optional image check uses Docker, curl, cmp, awk and getent on Linux. It starts a disposable container bound to loopback, checks every public file, confirms a missing path returns an error, checks the process user and removes the container.

```sh
node --test tests/*.test.mjs
docker build --pull -t orbit:local -f deploy/Dockerfile .
sh deploy/smoke.sh orbit:local
```

## Updating and removal

For a source installation, fetch a reviewed release or update a clean checkout with `git pull --ff-only`. Restart the static server or rerun the Compose build. For a registry installation, pull the desired tag and recreate the container. Delete the extracted directory when finished. Browser preferences can be cleared through site data for the local origin.
