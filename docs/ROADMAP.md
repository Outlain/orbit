# Development roadmap

These are proposed milestones. Only v0.1.0 is a usable simulation. Version numbers describe scope and carry no dates or promises of production readiness.

| Milestone | Outcome | How to check it |
| --- | --- | --- |
| v0.1.0 | Standalone visualization | Open the offline demo, test both projections and replay validation on a small screen. |
| v0.2.0 | Go dashboard and storage | Persist preferences, synchronize authorized devices and isolate demo from live mode. |
| v0.3.0 | Collector registration | Test enrollment, mutual TLS, renewal, expiry, revocation and rejection of unsupported controls. |
| v0.4.0 | Bitcoin Core | Compare peer counters, blocks and mempool with a local node. Measure polling costs. |
| v0.5.0 | Monero | Compare daemon results and optional XMRig and P2Pool data. Check restricted access. |
| v0.6.0 | XRP Ledger | Verify validated ledgers, partial capabilities and local administrative boundaries. |
| v0.7.0 | History | Check 30-day retention, gaps, resets and data minimization. |
| v0.8.0 | Encrypted backups | Restore onto a clean machine and check revoked identities and damaged archives. |
| v0.9.0 | Installation and hardening | Test upgrades, installer choices, rollback, resource use and multiple instances per coin. |
| v1.0.0 | Stable release | Complete end-to-end testing, security review, operating documentation and recovery drills. |

The first live integration should connect one Bitcoin Core instance end to end. Test multiple viewers, a busy node, interrupted connections and missing geographic information before adding further adapters.
