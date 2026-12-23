# Security model

Orbit v1.0.0-beta.1 is intended for a trusted private network. Keep both services behind a firewall. Limit 8443 to trusted browsers and 8444 to node machines. Do not expose the dashboard or a node's remote procedure call (RPC) interface to the internet. This beta has one shared administrator role and has not had an independent security audit.

## Browser access

Orbit generates an owner-only dashboard key. Anyone with the key can administer nodes and preferences. Protect the Docker host and persistent volume as carefully as the key. A signed-in session can pair or revoke a collector. Export and restore also require the current dashboard key.

- Browser HTTPS uses TLS 1.3. Compare the generated certificate's SHA-256 fingerprint with the trusted server console before signing in. A local DNS name supplies an address. The certificate identifies the service.
- A private issuer works with a local name such as `orbit.home.arpa`. Install the issuer's public root on clients. Keep the signing key private. [Installation](INSTALLATION.md) covers generated and custom certificates, including renewal and restart behavior.
- Sessions use random secure, HTTP-only, same-site cookies and end on sign-out, after seven days or at restart. Failed sign-ins are rate-limited in memory. Change the key and restart to invalidate all sessions after a suspected disclosure.
- The standalone demo is a set of public files with no private state or node access. Hosted Live and Simulation settings share the same access controls.

## Pairing and renewal

1. An administrator creates a single-use invitation for a specific coin. It expires in ten minutes or on restart. The server allows 32 pending invitations and 256 total registrations including revoked identities. Pairing attempts are limited to 60 per minute across the server.
2. Enter the collector CA fingerprint from the trusted console on the node VM. This fingerprint identifies the dashboard's private collector certificate authority, separate from the browser certificate. The agent checks the presented issuer and verifies the server certificate for Orbit's internal service name before sending the code. No public DNS record for that internal name is needed.
3. The collector generates a private key locally and sends a signed certificate request. Its private key stays on the node machine. Orbit records the assigned identity and a fingerprint of its public key. Keep codes out of shell arguments, reports and logs.
4. For subsequent connections, mutual TLS means each endpoint checks the other's certificate. Orbit also requires the registered key and active status. An administrator can pause, resume or permanently revoke access in **Manage → Nodes**. Revocation ends the stream. Remove the local service too if retiring a machine.
5. The agent normally renews its 90-day certificate with 30 days left and retries hourly on failure while the identity remains valid. A long pause or outage can require fresh pairing. Check clocks and certificate dates. The collector service renews its own leaf on connections as expiry approaches. The internal authority lasts ten years and limits the lifetime of certificates it signs. Plan a fresh authority and re-enrollment before it expires. Browser certificates have a separate lifecycle.

## Limits of trust

- The dashboard can select a bounded sampling interval. Agents accept no remote shell, arbitrary file or URL access, wallet call or generic RPC forwarding. A compromised collector could still submit false measurements for its own identity.
- Node credentials stay on the node VM. Use a dedicated account with the smallest practical privileges. Loopback HTTP can be plaintext within that VM. Local administrators and processes with access to those credentials can have greater privileges than the fixed calls Orbit issues. Some XRP Ledger peer details require administrative access. Accept reduced detail when elevated access is unsuitable.
- Orbit uses no host packet capture or analytics service. The dashboard sees public peer addresses in memory for optional local lookup. Signed-in viewers can see approximate locations and activity. An optional external origin service sees the node's public egress address. No such service is enabled by default.
- The database and raw volume contain private signing material. Protect storage and use [encrypted exports](BACKUP.md). Check restored identities before resuming them. A backup may predate a revocation. A compromised authority requires an isolated, fresh installation and new pairing for every trusted machine. Do not restore an affected issuer.
- Checksums on the release page detect changed downloads when the checksum file is trusted. They are distributed alongside the binaries and are not an independent publisher signature.

Keep keys, cookies, invitation codes, deployment identifiers, peer details, local configurations and archives out of public issues and commits. Reproduce problems in Simulation or with synthetic fixtures whenever possible.
