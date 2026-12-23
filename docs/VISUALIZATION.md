# Reading the dashboard

Start with **All nodes** to see a combined view. Select a coin to inspect its peers, storage and recent blocks or ledgers. **Insights** contains additional simulated statistics. Every value is illustrative in v0.1.0.

## Maps

- Switch between **Globe** and **Flat map** beside the view controls or in Settings. The flat map shows all longitudes at its initial zoom. Zoom in to pan. Reset restores framing. The globe supports dragging, a back-and-forth swing or continuous eastward or westward rotation.
- Overview land color and route color are independent. Choose one line color or a color for each node. A single-node page adopts its coin color. Satellite, boat and island artwork follows the land color.
- White pins mark simulated origins. Other endpoints and moving dots use their route color in both directions. A diamond marks a country estimate. Peers without even a country remain in **Connections** under **Unlocated**.
- Tor and I2P use symbolic satellites, islands or labeled boats. Both use the same dashed or solid line preference. Select a symbol to open its filtered connections. Symbols appear only when that network has peers.

## Traffic

A dot moving toward a white pin represents received bytes. A dot moving away represents sent bytes. The connection's inbound or outbound label records who initiated it. Either direction can carry traffic on any connection.

Each polling interval groups simulated activity by connection and direction. The default is 250 ms. A burst can become one dot. Change the interval in Settings, or choose **Compare** to see the choices above the map. A fixed or volume-based size and an independent travel speed affect the drawing. Globe rotation has its own speed.

## Origins and validation

One shared origin is the starting point. Try separate origins, select a preferred address family or split the view. A temporary lookup failure can keep a recent position before switching to a configured fallback. Those controls have no effect on a real VPN. Tor and I2P attach to a visual origin without claiming an underlying address family.

On a node page, the newest block or ledger appears in a horizontal strip. **Replay validation** repeats a visual effect without changing the chain. Scroll to inspect older items and return to the newest edge to follow subsequent updates. The simulation does not verify transactions or perform mining.
