#!/bin/bash
# Build TetherRevUI.dylib and TetherRev.dylib for 32-bit iOS 7-9.
# Uses plain clang + ld64.lld; no iOS SDK or Theos is required for these two
# binaries because all framework symbols are resolved at runtime.
set -euo pipefail
cd "$(dirname "$0")/.."

OUT="build/device"
mkdir -p "$OUT"

CFLAGS=(-target armv7-apple-ios9 -miphoneos-version-min=7.0 -O2
        -fobjc-arc -fobjc-runtime=ios-7.0
        -Wno-deprecated-declarations -Wno-unused-parameter
        -I device/src)

LDFLAGS=(-arch armv7 -dylib -platform_version ios 7.0 9.0
         -undefined dynamic_lookup -framework Foundation -framework UIKit)

echo "== compiling TetherRevUI"
clang "${CFLAGS[@]}" -c device/src/TetherRevUI.m -o "$OUT/TetherRevUI.o"
echo "== compiling TetherRev tweak"
clang "${CFLAGS[@]}" -c device/src/TetherRevTweak.m -o "$OUT/TetherRevTweak.o"

echo "== linking"
python3 scripts/macho_link.py "$OUT/TetherRevUI.dylib" "$OUT/TetherRevUI.o"

python3 scripts/macho_link.py "$OUT/TetherRev.dylib" "$OUT/TetherRevTweak.o"


echo "== built"
ls -l "$OUT"/*.dylib
file "$OUT"/*.dylib
