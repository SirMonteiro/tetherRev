# Native hotspot and the blue bar

TetherRev resolves the Apple Netrb client API at runtime and requests
global service state `0x3ff` for on and `0x3fe` for off. The iPad
owner confirmed that enabling test2 starts Personal Hotspot and exposes
`bridge100`. The Netrb request brings up the transport. The
[tetherrevd job](device.md) configures IPv4 and DHCP.

The test3 tweak guards its SpringBoard hook on the presence of
`SBStatusBarStateAggregator` and its tethering selectors. With TetherRev
enabled and **Show Blue Bar** off, it removes the native hotspot style
assertion after the tethering-state update. After the setting changes,
SpringBoard refreshes its normal tethering state. The hook does not change
the connected-client count or the Netrb state.
[iOS 9.3.3 runtime header](https://github.com/coolstar/iOS-9.3-SpringBoard-Headers/blob/ddd4874354bd35145cf2b800e1dfafffeb99622b/SBStatusBarStateAggregator.h#L43-L81).
