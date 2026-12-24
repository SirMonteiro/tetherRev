# TetherRev 1.0.1: settings controller and hotspot enable

## Fixed in 1.0.1

- The Settings pane now points at `TetherRevController` from
  `TetherRevUI.dylib`, so it is an editable list instead of a dead row.
- `TetherRev.dylib` calls Netrb global state `0x3ff` / `0x3fe` and
  `WiFiManagerClientSetMISDiscoveryState` on the same path TetherMe uses. That
  is what clears `NO-CARRIER` on the host USB interface.
- The controller writes `net.tetherrev.tetherrev` and posts
  `net.tetherrev.preferences`; `tetherrevd` reacts within two seconds.
- The Settings pane is the primary input. `tetherrevctl` remains the optional
  CLI.

## Build note

The host has clang for armv7 but no macOS ld64/32-bit-capable lld. The two
device dylibs are linked with `scripts/macho_link.py`, a narrow local linker
for TetherRev's own object shape. If that fails, `package_deb.sh` still builds
a shell/plist-only package, and the user can run `tetherrevhotspot` once.

## Expected behavior

1. Install the deb, respring/reboot.
2. Settings → TetherRev appears and is editable.
3. Toggle **Enable TetherRev**.
4. The tweak calls Netrb, the host interface leaves `NO-CARRIER`.
5. `tetherrevd` sets `10.43.0.2/24` and DNS; with **Reverse WAN** on it also
   sets the default route to `10.43.0.1`.
6. On the PC, `tetherrev` assigns `10.43.0.1/24`, serves DHCP and DNS, and
   (unless `--no-wan`) applies iptables NAT.
