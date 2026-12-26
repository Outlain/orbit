# Release status

| Version | Status |
| --- | --- |
| v0.1.0 | Standalone visualization and sample scenarios |
| v0.2.0 | Go dashboard, HTTPS sign-in and synchronized settings |
| v1.0.0-beta.1 | Paired collectors, three adapters, optional mining, live UI, 30-day history, encrypted recovery and Linux installation |
| v1.0.0-beta.2 | Node grouping, per-instance colors, searchable navigation, overview visibility and compact live updates |
| v1.0.0-beta.3 | Higher resolution globe and flat map, clearer origin labels, connection charts and block cards |

The beta combines the previously planned intermediate milestones in one prerelease. It remains a private-network application with one shared administrator key.

## Before a stable release

- Collect long-running results from busy, fully synchronized nodes and initial sync. Measure CPU, RPC latency and dashboard bandwidth with multiple viewers.
- Exercise upgrades, rotation, expiry and recovery with aged installations. Rehearse restoring a backup made before a collector was revoked.
- Test the installer on additional distributions and physical ARM64 hosts. Expand fixtures across supported daemon versions and real mining deployments.
- Review authentication, configuration boundaries, error handling and storage recovery independently before expanding exposure.

See [the test report](TESTING.md) and [changelog](../CHANGELOG.md).
