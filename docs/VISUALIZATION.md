# Reading the dashboard

Start with **All nodes** to see a combined view. Select a node to inspect its peers, available storage readings and recent blocks or validated ledgers. **Live** uses collector reports. **Manage → History** shows saved minute summaries. **Simulation** has three example nodes and can replay outages and validation. Check the mode before interpreting a reading.

## Browse and organize nodes

Open the **magnifying glass** beside the node tabs. Once there are more than four nodes, the navigation bar keeps **All nodes** and the current node. **Find node** opens the same directory without a long row of tabs.

1. **Find a node.** Type a name, ticker, coin name, group label or location. Choose a result to open its individual page. Press Enter to open the first match. Search is local to this screen.
2. **Choose Group by.** Select **Coin**, **Location**, **Custom** or **None**. The directory and overview cards follow the grouping. Location uses each node's primary visual origin, including a configured fallback. Unresolved nodes appear under **Unlocated**. Tor and I2P destinations never supply a group location.
3. **Make your own group.** Choose the pencil beside a node. Type a **Custom group** such as `Primary` or `Standby`, then press Enter or leave the field. Give several nodes the same label to group them together. Choose **Custom** to display those groups. Clear a name to return to **Ungrouped**. Labels accept up to 40 browser input characters.
4. **Distinguish two instances of one coin.** In the same editor choose **Node color**. Each instance keeps its own override. **Use coin color** restores the shared palette for that instance. To see different routes on the combined map, enable separate colors in Display settings. A single shared line color overrides individual route colors on the overview.
5. **Choose what to draw.** The eye toggles a node on both the globe and flat map. A group can also be shown or hidden. Clear a search before toggling an entire group. **Show all** restores every node. The visible count on the overview opens the directory again. If every node is hidden, the count offers **Show all** directly.

### What changes when you hide a node?

The combined map, moving dots, connection list and direction counts follow the visibility filter. Node cards, overall health, storage, individual pages and historical recording remain available. Hiding a node does not pause collection or restrict access to its readings. To disconnect a collector temporarily use **Manage → Nodes → Pause**.

For example, pair two Bitcoin nodes, name them **Bitcoin primary** and **Bitcoin standby**, and give the second one a blue override. Put both in a group called **Bitcoin servers**. Hide the standby with the eye to focus the globe on the primary. Selecting the standby's card still opens its own full view.

## What syncs

Open **Settings** using the gear in the header. On the Go dashboard each change saves automatically to the server. **Synced** confirms that the last edit was saved and the browser has a connection for updates. All signed-in devices share one profile per mode. Live and Simulation save independently. If two people change the same setting, the last saved value wins. Separate settings merge.

| Group | Shared choices |
| --- | --- |
| View | Globe or flat map, overview land color, one route color or per-node colors, Bitcoin, Monero and XRP colors |
| Organization | Grouping mode, custom labels, individual node colors and overview visibility |
| Motion | Rotation on or off, speed, swing or continuous, east or west, dot size and speed |
| Private networks | Satellites, islands or boats, dashed or solid routes |
| VPN locations | Shared or separate origins, IPv4 and IPv6 cities, priority, split view, Tor and I2P anchor, fallback cities, wait and last-location behavior |
| Simulation defaults | Traffic polling interval, quiet, normal or busy traffic, Monero mining display |

The search query, selected page, camera position, temporary pause, open menus, replay progress, failed lookup tests and peer outage scenarios stay on the current screen. An explicit rotation choice overrides the browser's reduced-motion default. Dragging the globe can pause it locally. Preview links can override saved choices while open. Use the base URL when comparing devices.

Opening `frontend/index.html` directly uses local storage where available. A standalone demo never sends its settings to the server.

## Maps

Orbit automatically renders both views at up to 3× resolution on high-density screens. It targets 3.2 megapixels on large canvases to limit drawing work. On an individual globe, look below uptime for the origin city. **Last known** marks a previous location during the wait period. **Fallback** marks your configured backup. Split origins and flat maps keep labels beside the pins.

- Switch between **Globe** and **Flat map** beside the view controls or in Settings. The flat map shows all longitudes at its initial zoom. Zoom in to pan. Reset restores framing. The globe supports dragging, a back-and-forth swing or continuous eastward or westward rotation.
- Overview land color and route color are independent. Choose one line color or a color for each node. A single-node page adopts its individual color when set and otherwise uses its coin color. Satellite, boat and island artwork follows the land color.
- White pins mark the current visual origins. Other endpoints and moving dots use their route color in both directions. A diamond marks a country estimate. Peers without even a country remain in **Connections** under **Unlocated**.
- Tor and I2P use symbolic satellites, islands or labeled boats. Both use the same dashed or solid line preference. Select a symbol to open its filtered connections. Symbols appear only when that network has peers.

## Traffic

A dot moving toward a white pin represents received bytes. A dot moving away represents sent bytes. The connection's inbound or outbound label records who initiated it. Either direction can carry traffic on any connection.

Each polling interval groups activity by connection and direction. In Live, Orbit animates differences between successive reported totals. It skips missing counters, first readings and resets. Some daemons only expose totals. These cannot animate individual peers. The default is 250 ms. A burst can become one dot. Change the interval in Settings, or in Simulation choose **Compare** to see the choices above the map. A fixed or volume-based size and an independent travel speed affect the drawing. Globe rotation has its own speed.

## Origins and validation

In Live, mount a [local database](INSTALLATION.md#6-place-live-connections-on-the-map) for direct peers. Choose fallback cities and optionally enable [address checks](../install/README.md) on the agents. Simulation has its own example locations. One shared origin is the starting point. Try separate origins, select a preferred address family or split the view. A temporary lookup failure can keep a recent position before switching to a configured fallback. Those controls have no effect on a real VPN. Tor and I2P attach to a visual origin without claiming an underlying address family.

On a node page, the newest block or ledger appears in a horizontal strip. In Live, a new reported tip triggers an animation. It represents the observed update. The node performs verification. In Simulation, **Replay validation** repeats a visual effect without changing the chain. Scroll to inspect older items and return to the newest edge to follow subsequent updates. The simulation does not verify transactions or perform mining.
