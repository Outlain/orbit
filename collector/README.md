# Node collector

Orbit v0.2.0 ships the Go dashboard. This directory reserves space for the future Go collector. There is no collector binary to build or service to start in this release.

- **Operators** can [check an existing node locally](../docs/NODE-SETUP.md) without changing its configuration.
- **Contributors** can review the [adapter mappings](../docs/COLLECTOR.md), [draft snapshot schema](../shared/node-snapshot.schema.json) and [proposed protocol](../docs/PROTOCOL.md).

The plan is one collector per node instance, with a shared transport and separate adapters for Bitcoin Core, Monero and XRP Ledger. See the [milestones](../docs/ROADMAP.md) for the order of implementation.
