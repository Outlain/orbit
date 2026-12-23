# Contributing to Orbit

- Treat `frontend/` as the runnable simulation. Keep it independent of external hosts and preserve direct file and static-server use. Explain each change in the changelog.
- Read [the design](docs/ARCHITECTURE.md) and [the roadmap](docs/ROADMAP.md) before implementing live features. Preserve visible mode labels and share the renderer across modes. Never replace missing live data with demo events.
- Keep the existing globe and flat map, shared route coloring, marker choices, display preferences and block strip usable on touch screens. Test the overview and all coin pages.
- Preserve the semantics in [the protocol](docs/PROTOCOL.md). Do not infer Tor or I2P locations. Keep node credentials local and avoid wallet operations, host packet capture, arbitrary remote execution and external telemetry.
- Use synthetic examples only. Never commit private addresses, deployment identifiers, account data, certificates, keys, secrets, backups, logs or captured peer data. Review staged files and container build inputs.
- Inspect the current GitHub head before local work. Preview UI changes with synthetic data, review the diff, test, recheck the remote head and preserve concurrent work. The server mode and standalone mode share the same renderer.
- Run `go test -race ./...` and `go vet ./...`. See [the backend guide](backend/README.md) for container and browser checks. Run `node --test tests/*.test.mjs` with Node.js 22 or later. For deployment changes run the container smoke test in [the backend guide](backend/README.md). Verify documentation links and schema examples when changing the contract.
- Keep third-party licenses and attribution intact. Publish a new version only when a release is intended.
