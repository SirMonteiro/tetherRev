# TetherRev Settings controller

The Settings pane uses `/Library/PreferenceLoader/Preferences/TetherRev.plist`
to show the TetherRev row. On iOS 7-9 a PreferenceLoader plist can appear but
not be editable unless a controller exists, so `TetherRevUI.dylib` is injected
into Preferences via MobileSubstrate and provides `TetherRevController`.

## How it is loaded

`TetherRev.plist` has `detail = TetherRevController`. PreferenceLoader resolves
that class from the injected dylib and instantiates it. The controller writes
the preference domain `net.tetherrev.tetherrev` and posts
`net.tetherrev.preferences` after every change.

## Keys

| Key | Type | Default |
|---|---|---|
| `Enabled` | bool | false |
| `WAN` | bool | true |
| `Interface` | string | auto |
| `Proxy` | bool | false |
| `ImageConvert` | bool | false |
| `CertHandling` | bool | false |

## Hotspot state

The separate `TetherRev.dylib` listens for `net.tetherrev.preferences` in
SpringBoard and Preferences and calls Netrb global state `0x3ff`/`0x3fe`,
matching TetherMe. That is what removes the host-side `NO-CARRIER` state. The
LAN address work is left to `tetherrevd`.

## CLI

`tetherrevctl` writes the same keys, so the Settings pane and CLI stay in sync.
