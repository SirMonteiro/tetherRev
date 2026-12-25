# Build the ARMv7 package with Theos on Linux

Use the Theos path that produced the working test2 Settings pane. The
project targets ARMv7 with the iPhoneOS 11.4 SDK and a deployment target
of iOS 7.0. The Linux iOS toolchain provides Clang 11.1, ld64, and ldid.

```sh
export THEOS="$HOME/theos"
export PATH="$THEOS/toolchain/linux/iphone/bin:$THEOS/bin:$PATH"
cd ~/projects/ipadUDPProxy/tethermeDecomp/tetherRev
make package
```

Find the package under `packages/`. The build signs the tweak, the
PreferenceLoader bundle executable, and the DHCP executable. It also
stages the launchd job and package-maintainer scripts. For an explicit
archive check, run `./scripts/verify_deb.sh packages/<package>.deb` with
the actual filename.

If restoring a Linux toolchain, use the full Theos iOS toolchain and SDK
under those paths. The older iOS 9.3 SDK referenced a missing
`liblaunch.dylib` on this Linux build. Theos's 11.4 SDK links ARMv7
binaries for the iOS 7.0 deployment target. The shell-only archive script
and the experimental Mach-O linker predate the working Settings bundle.
[Theos Linux installation](https://theos.dev/docs/installation-linux).
