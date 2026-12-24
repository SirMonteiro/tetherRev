#!/bin/bash
# Build the TetherRev Cydia package on any Linux/macOS host.
set -euo pipefail
cd "$(dirname "$0")/.."

PKG="com.tetherrev.tetherrev"
VERSION="${VERSION:-1.0.1}"
ARCH="iphoneos-arm"
ROOT="build/pkgroot"
WORK="build/deb"
DEB="dist/${PKG}_${VERSION}_${ARCH}.deb"

rm -rf "$ROOT" "$WORK" "$DEB"
mkdir -p "$ROOT" "$WORK" dist

cp -a package/data/. "$ROOT/"
chmod 0755 "$ROOT/usr/bin/tetherrevd" "$ROOT/usr/bin/tetherrevctl" "$ROOT/usr/bin/tetherrevhotspot"
chmod 0644 "$ROOT/Library/PreferenceLoader/Preferences/TetherRev.plist" \
          "$ROOT/Library/LaunchDaemons/com.tetherrev.tetherrevd.plist"

if [ -f build/device/TetherRevUI.dylib ]; then
  mkdir -p "$ROOT/Library/MobileSubstrate/DynamicLibraries"
  cp build/device/TetherRevUI.dylib "$ROOT/Library/MobileSubstrate/DynamicLibraries/"
  cp device/src/TetherRevUI.plist "$ROOT/Library/MobileSubstrate/DynamicLibraries/TetherRevUI.plist"
  chmod 0755 "$ROOT/Library/MobileSubstrate/DynamicLibraries/TetherRevUI.dylib"
  chmod 0644 "$ROOT/Library/MobileSubstrate/DynamicLibraries/TetherRevUI.plist"
fi
if [ -f build/device/TetherRev.dylib ]; then
  mkdir -p "$ROOT/Library/MobileSubstrate/DynamicLibraries"
  cp build/device/TetherRev.dylib "$ROOT/Library/MobileSubstrate/DynamicLibraries/"
  cp device/src/TetherRev.plist "$ROOT/Library/MobileSubstrate/DynamicLibraries/TetherRev.plist"
  chmod 0755 "$ROOT/Library/MobileSubstrate/DynamicLibraries/TetherRev.dylib"
  chmod 0644 "$ROOT/Library/MobileSubstrate/DynamicLibraries/TetherRev.plist"
fi

cat > "$WORK/control" <<EOF
Package: $PKG
Name: TetherRev
Version: $VERSION
Architecture: $ARCH
Description: USB NCM reverse-tethering LAN for legacy iOS, with optional WAN via the host and optional host proxy.
Maintainer: TetherRev contributors
Author: TetherRev contributors
Section: Networking
Depends: firmware (>= 7.0), firmware (<< 10.0), preferenceloader, mobilesubstrate
Installed-Size: $(du -sk "$ROOT" | awk '{print $1}')
EOF

cp package/control/postinst "$WORK/postinst"
cp package/control/prerm "$WORK/prerm"
cp package/control/postrm "$WORK/postrm"
chmod 0755 "$WORK/postinst" "$WORK/prerm" "$WORK/postrm"

printf '2.0\n' > "$WORK/debian-binary"

COPYFILE_DISABLE=1 tar --format=gnu --numeric-owner --owner=0 --group=0 \
  -czf "$WORK/control.tar.gz" -C "$WORK" ./control ./postinst ./prerm ./postrm
COPYFILE_DISABLE=1 tar --format=gnu --numeric-owner --owner=0 --group=0 \
  -czf "$WORK/data.tar.gz" -C "$ROOT" .

( cd "$WORK" && ar rc "$OLDPWD/$DEB" debian-binary control.tar.gz data.tar.gz )

echo "built $DEB"
ar t "$DEB"
tar -tzf "$WORK/data.tar.gz" >/dev/null
