# Encrypted backup and restore

**Built-in encrypted archives are planned.** For v0.2.0, use your existing protected backup system to copy the entire persistent volume while the dashboard is stopped. Run `docker compose stop`, take an encrypted volume or VM backup, then run `docker compose start`. Include the volume holding `/data` if it is outside the VM backup. Protect any custom TLS files separately.

For a restore, stop Orbit and restore that directory on an isolated instance of the same version. Preserve ownership and owner-only permissions on the key and certificate. Start one instance, verify the HTTPS fingerprint, sign in and check saved settings before putting it back in use. Treat copies as sensitive. Rotate exposed access keys and replace exposed certificate keys. Downloading source or pulling an image does not back up the volume.

The standalone simulation uses browser storage and has no built-in export. The sections below describe the future live backup format.

## What a live backup should contain

| Include | Exclude |
| --- | --- |
| Settings, node IDs, account records and display preferences | Active login sessions, invitations and temporary tokens |
| Collector registrations, revocations and internal issuer material needed to preserve trust | Collector private keys and node API credentials |
| Archive and database schema versions | Wallets, blockchain files, live peer lists and raw traffic |
| Optional historical summaries | External secrets managed outside Orbit |

A recovery archive containing the internal issuer's signing key is sensitive even if it excludes statistics. Use a maintained authenticated encryption library and a password-based key derivation function. Store the recovery passphrase separately. A lost passphrase may make restoration impossible.

## Planned export flow

1. Require administrator authentication and let the operator choose whether to include history.
2. Create a consistent snapshot with SQLite's [online backup API](https://sqlite.org/backup.html) and capture the matching issuer and registration state. Avoid copying an open database file in isolation.
3. Encrypt the archive and verify completion before making it available for download or moving it to a configured backup destination. Protect any temporary data and clean it up on failure.
4. Keep a separate copy and test restoration on an isolated instance. Scheduled exports should use protected secret storage. Never commit archives or recovery secrets to source control.

## Planned restore flow

1. Start a clean dashboard with collector access blocked. Keep the old instance offline to avoid two active issuers with the same identity.
2. Verify the archive's authenticity, supported format and database integrity in a staging area. Reject an incorrect passphrase or damaged archive before changing active state.
3. Review registrations and account privileges. A backup can predate a revocation. Reconcile later revocations before accepting traffic and require fresh pairing for uncertain identities.
4. Restore the service name or update local DNS. Install any externally managed browser certificate separately. Verify that the collector issuer and server identity are trusted and current.
5. Reopen collector access, check each node's first fresh report and verify settings and history. Collectors with valid identities should reconnect automatically. Re-pair expired or untrusted collectors.

If the signing key may have been exposed, establish a new trust chain and enroll collectors again. Restoring a compromised key would carry the compromise forward.
