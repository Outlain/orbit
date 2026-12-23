# Collector installer and command reference

Follow [Node setup by VM](../docs/NODE-SETUP.md) for a normal installation. The [installer](install.sh) is intended for Debian-family Linux with systemd. It expects a verified local release binary and checksum file. It performs no automatic package downloads, daemon configuration, firewall changes or network discovery.

## Instance layout

For `sudo sh install.sh btc`, the installer creates the following. Choose a different short lowercase name for each instance.

| Resource | Purpose |
| --- | --- |
| `orbit-btc` | Unprivileged system account and group with no login shell |
| `/usr/local/lib/orbit/btc` | Root-owned executable for this instance |
| `/etc/orbit/btc/config.json` | Local configuration, root-owned and readable by the service group |
| `/srv/orbit/btc/identity.json` | Owner-only identity, collector public certificate, issuer certificate and private key |
| `/etc/systemd/system/orbit-agent@.service` | Shared service template |
| `orbit-agent@btc` | Enabled service for this instance |

The service can write its private state. Its system files and configuration are read-only. Keep local credentials outside the writable state and restrict them to the individual service account. Avoid using temporary directories for persistent inputs. The systemd service has a private temporary directory.

## Installer actions

Run these in the release directory. Use one action at a time.

| Command | Behavior |
| --- | --- |
| `sudo sh install.sh btc` | Install, detect software, configure, check node access, pair and start. Refuses an existing account or installation. |
| `sudo sh install.sh btc --configure` | Repeat setup and restart. Reuses an existing identity. Keep the same coin and instance. |
| `sudo sh install.sh btc --pair` | Check the node and pair again. For an existing identity this requires explicit confirmation, stops the instance and removes the old identity. Revoke the old registration first. |
| `sudo sh install.sh btc --upgrade` | Verify and replace this instance's binary, then restart without changing settings or identity. |

An existing systemd template must match the release template. If a future version changes that unit, review its migration notes before changing a template shared by several instances.

## Manual commands

The CLI supports manual deployment on a host where the operator provides a dedicated account, configuration directory, private state directory and service manager. Use one private state directory per instance with mode `0700`. Run the following in a fresh directory as the intended service user with a locally built or verified executable.

```sh
umask 077
mkdir -m 700 state
./orbit-agent configure > config.json
./orbit-agent check -config config.json
```

The wizard writes JSON to standard output. Its prompts go to standard error. Check the configured files and permissions before pairing. The following example accepts a fingerprint from a trusted dashboard and an invitation through standard input. Use a private, interactive Bash terminal with shell tracing disabled.

```bash
read -r -p 'Collector CA fingerprint > ' fingerprint
read -r -s -p 'One-time invitation > ' invitation
printf '\n'
printf '%s\n' "$invitation" | ./orbit-agent pair -config config.json -state state -fingerprint "$fingerprint"
unset invitation
```

Run the process in the foreground to test it. Use a service manager for ongoing operation.

```sh
./orbit-agent run -config config.json -state state
```

## Configuration fields

| Field | Value |
| --- | --- |
| `dashboard` | HTTPS collector endpoint including the port, typically `https://orbit.home.arpa:8444` |
| `node.coin` | `BTC`, `XMR` or `XRP` |
| `node.url` | Loopback HTTP or HTTPS RPC base URL with a port |
| `node.cookie_file` | Absolute Bitcoin Core cookie path. Mutually exclusive with a username and password file. |
| `node.user`, `node.password_file` | Local RPC username and absolute path to a single-line password file. Monero uses HTTP Digest. Bitcoin and XRP Ledger use Basic. Configure both fields or leave both empty. |
| `node.xmrig_url`, `node.xmrig_token_file` | Optional local XMRig endpoint and bearer token file for XMR |
| `node.p2pool_file` | Optional local P2Pool stratum data file for XMR |
| `node.data_dir` | Optional dedicated XRP ledger data directory for storage measurement |
| `origin_ipv4`, `origin_ipv6` | Empty by default. Optional absolute path or HTTPS URL with a single plain-text public address for the corresponding family. |

Provide the password or token alone in a protected file. Never put secrets into URLs, the JSON configuration or command arguments. The reader rejects unknown settings. Restart the service after editing configuration.

To retire an instance, revoke its registration in Orbit and stop and disable the service. Remove local credential grants at the daemon. If deleting its files or service account, verify the instance name and confirm that no other process depends on those resources. Leave the systemd template installed while other instances still use it.
