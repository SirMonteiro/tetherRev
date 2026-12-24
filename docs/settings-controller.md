# TetherRev Settings controller

On iOS 7-9 a PreferenceLoader plist alone can show a row but will not be
editable unless a controller class exists in a loaded bundle. TetherRev ships
`TetherRevUI.dylib` into `/Library/MobileSubstrate/DynamicLibraries` and the
PreferenceLoader plist points at `TetherRevController`.

## Behavior

- `Enable TetherRev` writes `Enabled`.
- `Reverse WAN` writes `WAN`.
- `USB interface` writes `Interface`.
- `Use host proxy` writes `Proxy`.
- Every write calls `CFPreferencesAppSynchronize` and posts
  `net.tetherrev.preferences`.

`TetherRev.dylib` listens for that notification in SpringBoard and Preferences.
`tetherrevd` listens by polling the same domain every two seconds.

## Why a controller dylib

A static plist with `PSSwitchCell` entries writes preferences directly, but on
iOS 7-9 a PreferenceLoader entry without a controller often does not open at
all. The controller is the smallest change that makes the pane usable while
keeping the rest of the package shell-only.
