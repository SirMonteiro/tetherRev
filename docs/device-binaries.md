# TetherRev device binaries

The device side now has two optional MobileSubstrate dylibs:

- `TetherRev.dylib` — injected into SpringBoard and Preferences. It listens
  for `net.tetherrev.preferences` and calls the same private Netrb/mobile-WiFi
  functions TetherMe uses to take the device out of `NO-CARRIER`.
- `TetherRevUI.dylib` — injected only into Preferences. It provides
  `TetherRevController`, the class named by the PreferenceLoader plist. This is
  what makes the TetherRev pane editable instead of just appearing.

The setting changes are written to `net.tetherrev.tetherrev` and posted as
`net.tetherrev.preferences`. `tetherrevd` is a shell daemon that reacts within
2 seconds, so the user never needs a PC CLI or an iPad terminal.

## Build

`scripts/build_device.sh` compiles both sources with clang for armv7. It does
not use Theos or a full iPhoneOS SDK; the two sources intentionally restrict
themselves to a small compatibility header and runtime symbol lookup.

If clang or a 32-bit ARM linker is unavailable, `scripts/package_deb.sh` still
builds a valid shell/plist-only package. The device then falls back to writing
the preferences from `tetherrevctl` and does not patch Netrb automatically.
