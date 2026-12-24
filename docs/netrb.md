# TetherRev Netrb hotspot path

TetherMe's ARMv7 evidence shows the hotspot control comes from Apple Netrb:

- `_NETRBClientCreate`
- `_NETRBClientGetGlobalServiceState`
- `_NETRBClientSetGlobalServiceState` with `0x3ff` enable / `0x3fe` disable
- `_WiFiManagerClientSetMISDiscoveryState`

`TetherRev.dylib` repeats that sequence. It resolves the symbols with `dlsym`
from `Netrb.framework` and `MobileWiFi.framework`, which keeps the dylib free
of private headers and lets it build without an iPhoneOS SDK.

The host USB interface leaves `NO-CARRIER` only after this call succeeds. If
the dylib is not installed, `tetherrevhotspot` sends the same request through
the notification path, and `tetherrevd` still handles addresses and routing.

## Scope

TetherRev does not patch `misd`, PacketFilter, CoreTelephony, or carrier
entitlements. It only asks the device to start the native hotspot, then treats
the USB interface as a normal LAN.
