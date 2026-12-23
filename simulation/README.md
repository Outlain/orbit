# Built-in simulation

Use the [Go dashboard or standalone frontend](../docs/INSTALLATION.md). For the hosted version, sign in first and then open a scenario at the dashboard root. Use `/?simulation=1` to open the saved simulation even with paired nodes. The simulator uses the same rendering code for all views. The browser generates sample traffic and block events locally. Each reload starts a fresh session.

Append a query or a page name to the local dashboard URL to start a scenario.

| Suffix | What to try |
| --- | --- |
| `?view=map&markers=boats&vpn=demo` | Flat map with separate origins and Tor and I2P boats |
| `?view=globe&markers=islands#monero` | Rotating globe on the Monero page |
| `?markers=satellites#bitcoin` | Bitcoin with private network markers to the side |
| `?vpn=dual` | Different IPv4 and IPv6 origins |
| `?poll=compare` | Change the sampling interval without leaving the map |
| `?simulation=1#xrp` | Watch the latest validated ledger animation |

Open the magnifying glass to try [node organization](../docs/VISUALIZATION.md#browse-and-organize-nodes). For example, group by location in the separate-origin scenario. Give two nodes the same custom label, change one node’s color and hide a group from the overview. **Show all** restores the routes. The simulation always uses three example nodes and has its own preferences.

Use **Simulation** to test a failed address lookup separately from loss of peer activity. Use **Settings** to choose appearance and timing. A preview parameter can override a saved choice when the page loads. Choose Simulation to return to saved simulation defaults.

The scenario logic is bundled with the frontend for offline use. See [polling.js](../frontend/polling.js), [locations.js](../frontend/locations.js) and [blocks.js](../frontend/blocks.js).
