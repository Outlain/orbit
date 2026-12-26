# Encrypted backup and recovery

**Manage → Backups** exports one encrypted `.age` file from the running dashboard. Keep it private. Losing both the archive passphrase and the original installation makes recovery from that archive impossible.

## Export

1. Sign in. Open **Manage → Backups**.
2. Enter your current dashboard key again. Choose a separate, strong and unique backup passphrase of at least 16 characters, and save it in a password manager.
3. Choose whether to include history. Select **Download encrypted backup** and confirm the download finished. Store a copy off the dashboard machine, separate from the passphrase.
4. Test recovery on an isolated fresh dashboard. Record when you took the backup. Retire obsolete archives according to your own retention policy.

Orbit reads a consistent logical SQLite snapshot, compresses it in memory and encrypts the archive through [age](https://pkg.go.dev/filippo.io/age) with a passphrase recipient. Export operations run one at a time. This beta limits archives to 64 MiB encrypted and 256 MiB uncompressed. Allow spare memory for encryption and recovery. If a large export fails, try excluding history.

| Included | Managed separately |
| --- | --- |
| Simulation and live settings, including group labels, color overrides and overview visibility | Dashboard key and browser HTTPS certificate |
| Collector names, public key references, overrides and revocations | Local collector private identities and configurations |
| The internal collector CA and its signing key | Wallets, node credentials and blockchain files |
| Optional retained minute summaries | Browser sessions, pending invitations, live peer details and geolocation database |

Beta.3 uses the same encrypted archive format as beta.2 and can restore exports from both beta.1 and beta.2. When importing from beta.1, grouping and visibility settings start at their defaults. Group names can reveal information about how you organize systems, so keep archives and dashboard access private.

## Restore onto a new server

1. Start the same version on a separate **fresh volume**. Keep the collector port inaccessible to existing agents during recovery. Use a distinct Compose project name when testing a second installation. Never have two production issuers active for the same collectors.
2. Verify the destination browser certificate and sign in using the **destination** dashboard key. Go directly to **Manage → Backups → Restore instead**. Changing settings or pairing a node makes this volume ineligible for restore.
3. Select the encrypted archive. Provide the destination dashboard key and the original archive passphrase. Choose **Restore on this dashboard**. Authentication, format and content checks run before the database transaction can commit. A wrong passphrase, corrupted file or existing configuration stops recovery.
4. Verify the restored settings and sample history. The destination keeps its own browser key and certificate. Restart the dashboard and check its logged collector CA fingerprint against your trusted record from the original server.
5. All previously active collectors start **paused**. Compare the roster with your current records. Revoke any identities retired since the backup was made. Archived revocations remain in force. Restore local certificates, the MMDB file or any external configuration separately as needed.
6. Stop the old production dashboard before switching addresses. Point the original local DNS name to the new VM or update the collector's dashboard URL. Restore restricted network access. Resume each trusted identity in **Manage → Nodes**, then compare its live measurements to its daemon. An expired or lost agent identity requires fresh pairing.

For a separate VM or volume backup, stop Orbit before copying the whole data volume and protect that copy with encryption. A raw volume copy contains plaintext keys. The built-in export is manual. Schedule infrastructure backups separately if required.
