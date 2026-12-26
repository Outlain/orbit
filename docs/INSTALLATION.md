# Install Orbit v1.0.0-beta.3

Install **one Go dashboard** on the VM that will serve your phone and computers. One non-root Docker container includes the dashboard, simulation, collector service and SQLite database. After signing in, install one [agent on each node VM](NODE-SETUP.md). The collector installer supports Linux AMD64 and ARM64 with systemd. The Orbit dashboard does not install cryptocurrency daemons or modify your router.

For an existing installation, follow [the beta.1 or beta.2 upgrade](#upgrade-from-beta1-or-beta2) or [the v0.2.0 migration](#upgrading-from-v020) before replacing anything.

## 1. Get the Compose file

On the **dashboard machine**, use Linux with Docker Engine, the Docker Compose plugin and curl. Check that the first two commands work. Use an account authorized to manage Docker. A Docker administrator can read the dashboard key.

```sh
docker version
docker compose version
mkdir orbit
cd orbit
curl -fsSLo compose.yaml https://raw.githubusercontent.com/Outlain/orbit/v1.0.0-beta.3/deploy/compose.yaml
```

This downloads the recipe for starting the published image. Keep the directory for future maintenance. Run the remaining Compose commands from it. With an existing source checkout, you can instead enter its `deploy` directory and use the included `compose.yaml`.

## 2. Choose who can connect

### Phone and desktop on a trusted network

Use a stable private address for the dashboard VM. A DHCP reservation tells your router to keep assigning it the same address. Find that address on the dashboard VM and open the local settings file.

```sh
ip -brief -4 address show scope global
nano .env
```

Choose the VM's network interface that your devices can reach. Omit the slash and prefix length. Replace the placeholder in the first line with that private address. Save with Ctrl+O, Enter and Ctrl+X.

```dotenv
ORBIT_BIND=<dashboard VM private IPv4 address>
ORBIT_HOSTS=orbit.home.arpa
ORBIT_PORT=8443
ORBIT_COLLECTOR_PORT=8444
```

- `ORBIT_BIND` selects which local address Docker listens on. Limit access to trusted devices at your network firewall. Allow TCP port 8443 only where needed. Keep this dashboard off the public internet.
- `ORBIT_HOSTS` lists the names or addresses the generated certificate covers. Configure your local DNS server to resolve `orbit.home.arpa` to the VM's private address. DNS is your network's address book. Alternatively, set this line to the same bare private address as `ORBIT_BIND` and use the address in the browser. A comma-separated list can cover both. No public domain, port forwarding or reverse proxy is required.
- `ORBIT_PORT` is the browser-facing port. Use that number in the URL. The container always listens on 8443 with this Compose file.
- `ORBIT_COLLECTOR_PORT` defaults to 8444. Allow the node VMs to reach this TCP port on the dashboard VM. Enter this port when the installer asks for the collector URL. Publishing only 8443 leaves the simulation usable but prevents pairing. No inbound collector port is needed on the node VMs.

Keep `.env` and local certificate overrides out of source control. If several network interfaces are present, verify Docker's port bindings and firewall rules from an allowed device and from a network that should have no access.

### This computer only

For a fresh local test, skip the network setup and create a local-only `.env`. The command below replaces that file. Run it only in a new directory.

```sh
printf 'ORBIT_BIND=%s\n' "$(getent ahostsv4 localhost | awk 'NR==1 {print $1}')" > .env
```

Use [https://localhost:8443/](https://localhost:8443/) on that same computer. A phone’s localhost points to the phone itself. This local-only test also keeps the collector listener on this host. Change the bind address before connecting separate VMs.

## 3. Start Orbit and verify its identity

```sh
docker compose config --quiet
docker compose pull
docker compose up -d
docker compose ps
docker compose logs orbit
```

The first command validates the configuration. Pull downloads `ghcr.io/outlain/orbit:v1.0.0-beta.3`. The third starts the service in the background. Check that it stays running. On first start it creates a persistent volume, a private dashboard key, a browser HTTPS certificate, the collector certificate authority and the database. The logs show two fingerprints. The HTTPS one identifies the browser service. The collector CA one identifies the issuer for node pairing.

On a client, open [https://orbit.home.arpa:8443/](https://orbit.home.arpa:8443/) or your chosen address. A self-signed certificate can trigger a warning because your browser does not yet know the issuer. View the certificate details and compare its **SHA-256 fingerprint** with the string printed by the trusted server console. Stop if they differ. If the device cannot show the fingerprint or accept a verified certificate, use the custom certificate option below.

## 4. Sign in and test shared settings

On the dashboard VM, retrieve the access key in a private terminal.

```sh
docker compose exec orbit /orbit key
```

1. Enter that key in the sign-in form. Store it in a password manager. Anyone with this key and network access can change the same settings.
2. On another device, open the same dashboard address, verify the certificate and sign in with the same key.
3. Open **Settings** on both. Choose **Flat map** and **Boats** on the first. The second should update immediately. Try changing the dot speed on the second and watch the first.
4. Wait for **Synced** before closing the page. Reload both. The preferences should remain. The simulated traffic starts afresh in each browser.
5. Use **Settings → Sign out** to end that session. Sessions expire after seven days or a server restart. Reuse the private key from this step to sign in again.

See [every setting and what stays local](VISUALIZATION.md). The first page shows **Simulation** until you pair a collector. The **Live** link opens the real dashboard even when empty. Use **Simulation** to return to the examples. The two profiles are independent.

## 5. Connect the node VMs

1. Read the [collector setup guide](NODE-SETUP.md) and complete the local access check on one node at a time. Select the matching coin in the installer.
2. On the dashboard choose **Manage → Nodes**. Enter a recognizable name and select the coin. Click **Create pairing code**. The private code expires in ten minutes.
3. At the installer prompt, enter the collector CA fingerprint from your trusted server console and then the code. Each machine gets its own identity. The browser sign-in key belongs only in the browser.
4. Choose **Refresh** in Manage. After pairing, open **Live** and compare the readings with the actual daemon. Open the dashboard root again to land on Live automatically. If the collector is connected but the node is unavailable, check local RPC access on the node VM.
5. Under **Settings → Traffic polling**, select a live default. To set a different interval on one collector use **Manage → Nodes → Polling**. The agent can slow down if its calls take too long. **Pause** temporarily denies access. **Resume** permits reconnection. **Revoke** permanently blocks that identity. Re-enrollment requires a fresh invitation.

## 6. Place live connections on the map

A route needs two endpoints. The simplest setup uses an offline lookup database for peers and a manually selected fallback city for your node.

1. Obtain a licensed City or Country database in MaxMind DB format. For example, use the [GeoLite2 database instructions](https://dev.maxmind.com/geoip/geolite2-free-geolocation-data/). Extract the actual `.mmdb` file from the download. No provider account or license key goes into Orbit.
2. Place the file at `geo/peers.mmdb` beside `compose.yaml` on the dashboard VM. Directories need traversal permission and the file must be readable by the container's numeric user 65532. This file contains provider data. Keep it out of the public repository.
3. Create `compose.override.yaml` next to `compose.yaml` with the following mapping. If you already have a custom certificate override, merge the environment keys and volume entries into the existing service.

```yaml
services:
  orbit:
    environment:
      ORBIT_GEO_DB: /geo/peers.mmdb
    volumes:
      - ./geo:/geo:ro
```

4. Run `docker compose config --quiet`, then `docker compose up -d`. Check **Manage → Nodes** for the database status. To update the database, replace the file atomically and restart Orbit. Avoid overwriting a file while it is memory-mapped.
5. On **Live → Settings → Node locations** choose **Shared** or **Separate**, then set a **Fallback** city. This is a visual approximation. For automated detection, configure the [optional IP sources](../install/README.md) on the individual node VM. The default makes no public IP lookup. If you enable an external HTTPS source it sees the VM’s egress address. It never receives peer addresses.
6. Without an MMDB file, direct peers appear in Connections without a guessed location. Without a usable origin, routes have no starting point. Tor and I2P use symbolic endpoints and can still animate with a configured fallback. Test map styles at any time using **Simulation**.

## 7. Maintain or update the installation

```sh
docker compose stop
docker compose start
```

These commands stop and start the same installation. Settings, the access key and the generated HTTPS identity live in the named volume mounted at `/data`. Recreating the container preserves that volume. Avoid `docker compose down -v`, deleting the volume or changing the Compose project name. Use one dashboard process per volume. Before upgrading, make a protected copy as described in [Backups](BACKUP.md).

To move to a newer release, check the [changelog](../CHANGELOG.md) and its Compose file for changes. Set `ORBIT_IMAGE` in `.env` to the published version you want, then run the following.

```sh
docker compose pull
docker compose up -d
docker compose ps
```

A GitHub commit does not update a running VM. Each image version stays pinned until you change it. For rollback, use the older image with a compatible volume or restore the pre-upgrade copy.

### Upgrade from beta.1 or beta.2

The visual improvements ship in the dashboard image. Beta.3 uses the same settings and backup formats as beta.2. The collector protocol, systemd service, ports and data volume are unchanged. Keep your existing agents and pairings. New agents can use the [beta.3 downloads](NODE-SETUP.md#2-download-the-matching-release-on-each-node-vm).

1. On the dashboard VM, open your existing Compose directory. Save a [protected backup](BACKUP.md) before upgrading. Keep the previous image tag and a copy of the original volume for rollback. Once you save new preferences, beta.1 cannot read that newer settings format.
2. Open `.env` with `nano .env`. Add or replace the following line, leaving the other settings intact.

```dotenv
ORBIT_IMAGE=ghcr.io/outlain/orbit:v1.0.0-beta.3
```

3. Use your existing Compose project. Check that the second command prints the beta.3 image. If you have a hardcoded image tag in your own Compose file or an override, change that tag as well before proceeding.

```sh
docker compose config --quiet
docker compose config --images
docker compose pull orbit
docker compose up -d orbit
docker compose ps
docker compose logs --tail 20 orbit
```

4. Refresh each open browser and sign in again with the same key. Check that your existing collectors reconnect, inspect a saved history period, then try [grouping two nodes](VISUALIZATION.md#browse-and-organize-nodes). Upgrading from beta.2 preserves your colors, groups and hidden routes. When upgrading from beta.1, nodes start with the original coin colors and all routes visible. A new collector starts visible even if other nodes were hidden.
5. For rollback, stop the upgraded dashboard. Restore the original volume and image tag together. Do not have both server processes writing to the same volume.

### Upgrading from v0.2.0

Stop Orbit and take a protected backup of the existing data volume and local configuration first. Keep the same Compose project name and volume. Download the beta Compose file to a separate file for review. The previous recipe publishes only the browser port. Changing the image tag alone will leave the agent port closed.

```sh
curl -fsSLo compose.beta.yaml https://raw.githubusercontent.com/Outlain/orbit/v1.0.0-beta.3/deploy/compose.yaml
diff -u compose.yaml compose.beta.yaml
```

After reviewing differences, apply the new image and collector port to your local recipe, preserving custom settings. Update any explicit `ORBIT_IMAGE` override to `ghcr.io/outlain/orbit:v1.0.0-beta.3`. Run the pull and startup commands above. On first startup Orbit keeps your simulation preferences, sign-in key and browser certificate and creates a separate live profile. Check the two ports and sign in again. Roll back using the saved pre-upgrade volume and recipe if needed.

**Coming from v0.1.0** — Stop the old HTTP simulation when ready. Use the new Compose file, HTTPS port and named volume. The earlier browser's local preferences remain separate. Choose your preferences once on the new server. Orbit never uploads an old browser profile automatically.

**Replace a lost or disclosed key** — You can look up the existing key again with the command in step 4. To replace it, run all three commands below. Restarting activates the replacement and ends existing sessions.

```sh
docker compose exec orbit /orbit rotate-key
docker compose restart orbit
docker compose exec orbit /orbit key
```

## Optional custom HTTPS certificate

To use an existing private certificate authority, issue a server certificate for the exact local name you use. Install that authority's public root on your trusted clients. Keep the issuer's signing key separate. Put the server certificate chain and its matching unencrypted server key in a protected `certs` directory beside the Compose file. Give container user 65532 read access without making the private key world-readable.

Create `compose.override.yaml` beside `compose.yaml` with these contents.

```yaml
services:
  orbit:
    environment:
      ORBIT_TLS_CERT: /certs/server.crt
      ORBIT_TLS_KEY: /certs/server.key
    volumes:
      - ./certs:/certs:ro
```

Run `docker compose up -d` to recreate with the override. Orbit checks that the pair matches, is valid for HTTPS and covers each explicit `ORBIT_HOSTS` entry. Manage renewal yourself and restart after replacing files. Without an override, Orbit generates a one-year certificate and checks renewal at startup within 30 days of expiry. Restart before expiry. A changed host list or renewal changes the fingerprint. Verify the replacement on each device.

## Troubleshooting

| Symptom | Check |
| --- | --- |
| Phone cannot reach the dashboard | Check the VM address, local name resolution, allowed network path and port. Use HTTPS. A loopback-only bind only works on that host. |
| Sign-in returns to the form | Check cookies, the current server key and the server clock. After repeated failures, wait a minute. |
| Reconnecting or unsaved | Leave the tab open. Check connectivity and free disk space, then wait for **Synced**. Unsaved changes are held only in the open page. |
| Changes appear on one device only | Use the same server on both, remove preview query parameters and confirm both sessions say **Synced**. Standalone files use browser storage. |
| Service restarts repeatedly | Check `docker compose logs orbit`, paths and permissions on the data volume and optional certificate files. Keep logs private. |

## Other ways to run

For a completely offline simulation, open `frontend/index.html` in the [source archive](https://github.com/Outlain/orbit/archive/refs/tags/v1.0.0-beta.3.zip). This works independently of the server. For native Go, development builds and automated checks, see [backend instructions](../backend/README.md).
