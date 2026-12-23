# Install Orbit v0.2.0

Install **one Go dashboard** on the machine that will serve your phone and computers. One Docker container includes the dashboard, simulation and SQLite settings storage. The container runs without root privileges. Leave the Bitcoin, Monero, XRP Ledger and anonymity router machines unchanged. See [node preparation](NODE-SETUP.md) for the current checks and planned collector installation.

## 1. Get the Compose file

On the **dashboard machine**, use Linux with Docker Engine, the Docker Compose plugin and curl. Check that the first two commands work. Use an account authorized to manage Docker. A Docker administrator can read the dashboard key.

```sh
docker version
docker compose version
mkdir orbit
cd orbit
curl -fsSLo compose.yaml https://raw.githubusercontent.com/Outlain/orbit/v0.2.0/deploy/compose.yaml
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
```

- `ORBIT_BIND` selects which local address Docker listens on. Limit access to trusted devices at your network firewall. Allow TCP port 8443 only where needed. Keep this dashboard off the public internet.
- `ORBIT_HOSTS` lists the names or addresses the generated certificate covers. Configure your local DNS server to resolve `orbit.home.arpa` to the VM's private address. DNS is your network's address book. Alternatively, set this line to the same bare private address as `ORBIT_BIND` and use the address in the browser. A comma-separated list can cover both. No public domain, port forwarding or reverse proxy is required.
- `ORBIT_PORT` is the browser-facing port. Use that number in the URL. The container always listens on 8443 with this Compose file.

Keep `.env` and local certificate overrides out of source control.

### This computer only

For a fresh local test, skip the network setup and create a local-only `.env`. The command below replaces that file. Run it only in a new directory.

```sh
printf 'ORBIT_BIND=%s\n' "$(getent ahostsv4 localhost | awk 'NR==1 {print $1}')" > .env
```

Use [https://localhost:8443/](https://localhost:8443/) on that same computer. A phone's localhost points to the phone itself.

## 3. Start Orbit and verify its identity

```sh
docker compose config --quiet
docker compose pull
docker compose up -d
docker compose ps
docker compose logs orbit
```

The first command validates the configuration. Pull downloads `ghcr.io/outlain/orbit:v0.2.0`. The third starts the service in the background. Check that it stays running. On first start it creates a persistent volume, a private dashboard key, a self-signed HTTPS certificate and the settings database.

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

See [every setting and what stays local](VISUALIZATION.md). The **Simulation** label remains visible throughout. This release has no live switch.

## 5. Maintain or update the installation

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

For a completely offline simulation, open `frontend/index.html` in the [source archive](https://github.com/Outlain/orbit/archive/refs/tags/v0.2.0.zip). This works independently of the server. For native Go, development builds and automated checks, see [backend instructions](../backend/README.md).
