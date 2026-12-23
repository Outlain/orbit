# Security model

## Current release

**v0.1.0 is a static simulation with no built-in access control.** Keep it local unless you deliberately configure a protected hosting environment. It requires no node credentials, wallets, certificates or pairing codes. Never enter real secrets into demo controls or include them in bug reports. The browser stores display choices locally. Hosting software can still log web requests.

## Planned live dashboard

The live design separates browser access from collector access. The dashboard authenticates users. The collector holds the node credentials and performs a fixed set of local reads. Access to one interface must never grant access to the other.

### Browser HTTPS

Generate a self-signed certificate for first use and allow an operator to replace it with a custom certificate and private key. A local DNS name under [home.arpa](https://www.rfc-editor.org/rfc/rfc8375.html) can resolve through a private resolver. DNS supplies an address. The certificate authenticates the server.

For initial setup, verify the server fingerprint through a trusted channel such as the server console before submitting credentials. For warning-free browsing with a private issuer, install the issuer's public root certificate on each trusted client and use a hostname covered by the server certificate. Keep the issuer's private key off client devices. Browser certificate replacement should leave collector identities intact.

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
