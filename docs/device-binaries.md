# Device binaries

| Packaged path | Role |
| --- | --- |
| `/Library/MobileSubstrate/DynamicLibraries/TetherRev.dylib` | Requests native hotspot state. Implements the SpringBoard blue bar preference. |
| `/Library/PreferenceBundles/TetherRevUI.bundle/TetherRevUI` | Preferences bundle executable with `TetherRevController`. |
| `/usr/bin/tetherrevdhcp` | Foreground DHCP server for one PC on the selected USB interface. |
| `/usr/bin/tetherrevd` | launchd-managed shell script that configures the alias and supervises DHCP. |
| `/usr/bin/tetherrevctl` | Optional preference and status command. |

Build and sign the ARMv7 binaries with [Theos](linux-theos-toolchain.md).
The older shell-only packaging experiments do not include the
working test2 Settings bundle or the test3 DHCP executable.
