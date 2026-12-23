# Security model

**v0.2.0 has one shared dashboard profile.** Use it only on a trusted private network. Every signed-in device can edit all display preferences. Orbit creates a random dashboard key and keeps it in an owner-only file. Read it privately on the host. Anyone with access to the data volume or Docker daemon can read it. Keep the key, cookies, private certificates and backups out of public reports.

The HTTPS service uses TLS 1.3. Sessions use a random secure, HTTP-only, same-site cookie and expire after seven days or a restart. Sign out from Settings to revoke one session. Rotate the key and restart to invalidate all sessions. The server temporarily counts failed sign-ins by address in memory for rate limiting. It does not record access logs or send telemetry. Other network software can have its own logs.

The standalone frontend is a static offline demo without authentication. Neither mode needs real node credentials. See [installation](INSTALLATION.md) for initial verification and changing the certificate.

## Browser HTTPS

Orbit generates a self-signed certificate for first use. Operators can replace it with a custom certificate and private key. A local DNS name under [home.arpa](https://www.rfc-editor.org/rfc/rfc8375.html) can resolve through a private resolver. DNS supplies an address. The certificate authenticates the server.

For initial setup, verify the server fingerprint through a trusted channel such as the server console before submitting credentials. For warning-free browsing with a private issuer, install the issuer's public root certificate on each trusted client and use a hostname covered by the server certificate. Keep the issuer's private key off client devices. Browser certificate replacement should leave collector identities intact.

## Planned live dashboard

The live design separates browser access from collector access. The collector will hold the node credentials and perform a fixed set of local reads. Access to one interface must never grant access to the other.

### Collector pairing and renewal

1. An authenticated administrator creates a single-use invitation. The proposed expiry is ten minutes. Limit attempts and invalidate the invitation on successful use.
2. The installer verifies the collector service's certificate against a trusted fingerprint before sending the invitation. Keep pairing codes out of URLs and logs.
3. The collector generates its own key pair locally. The private key stays on that machine. The dashboard's internal certificate authority signs a certificate bound to the approved collector identity.
4. The collector initiates a secure WebSocket connection. Mutual TLS verifies the service and the collector on each new connection. Check the registered identity and revocation state before accepting reports.
5. For a proposed 90-day certificate, request renewal around day 60 using the current valid identity. Retry with backoff and alert before expiry. Require fresh enrollment if trust can no longer be established. Plan an overlap when rotating the issuing authority.

An administrator must be able to revoke a single identity, disconnect its active sessions and reject later reconnects. A compromised issuer requires a separate trust recovery procedure.

### Limits on remote control

An outbound WebSocket carries messages both ways. Authenticate each action, validate message formats and enforce limits on message size and frequency. The collector should accept only approved monitoring operations such as selecting a bounded polling interval, signaling active viewers or requesting a fresh report. Reject unknown actions, shell commands, arbitrary URLs, file paths and generic node API forwarding.

Use the least privilege available for each local interface. Some methods, including the XRP Ledger [peers method](https://xrpl.org/docs/references/http-websocket-apis/admin-api-methods/peer-management-methods/peers), require elevated access. If a method is unavailable, show supported totals and mark details unavailable. Never expand permissions automatically.

See the OWASP guidance on [WebSockets](https://cheatsheetseries.owasp.org/cheatsheets/WebSocket_Security_Cheat_Sheet.html) and [transport security](https://cheatsheetseries.owasp.org/cheatsheets/Transport_Layer_Security_Cheat_Sheet.html). The implementation must be tested before these design controls can be relied upon.
