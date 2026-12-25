#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

deb=${1:-$(cat .theos/last_package)}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
members=$(ar t "$deb")
control=$(awk '/^control\.tar(\.|$)/' <<<"$members")
data=$(awk '/^data\.tar(\.|$)/' <<<"$members")
ar p "$deb" "$control" >"$tmp/$control"
ar p "$deb" "$data" >"$tmp/$data"
mkdir "$tmp/control" "$tmp/data"
tar -xf "$tmp/$control" -C "$tmp/control"
tar -xf "$tmp/$data" -C "$tmp/data"
grep -Fx 'Package: com.tetherrev.tetherrev' "$tmp/control/control"
grep -Fx 'Architecture: iphoneos-arm' "$tmp/control/control"
for script in postinst prerm postrm; do
    test -x "$tmp/control/$script"
    sh -n "$tmp/control/$script"
done

for executable in \
    'Library/MobileSubstrate/DynamicLibraries/TetherRev.dylib' \
    'Library/PreferenceBundles/TetherRevUI.bundle/TetherRevUI' \
    'usr/bin/tetherrevdhcp'; do
    test -x "$tmp/data/$executable"
    llvm-lipo "$tmp/data/$executable" -verify_arch armv7
    if ! llvm-objdump --macho --private-headers "$tmp/data/$executable" |
        awk '/cmd LC_CODE_SIGNATURE/ {signed=1} END {exit !signed}'; then
        echo "Missing Mach-O code signature: $executable" >&2
        exit 1
    fi
    printf '%s\n' "$executable"
done

for script in tetherrevd tetherrevctl; do
    test -x "$tmp/data/usr/bin/$script"
    sh -n "$tmp/data/usr/bin/$script"
done

python3 - "$tmp/data" <<'PY'
import pathlib
import plistlib
import sys

root = pathlib.Path(sys.argv[1])
bundle = root / "Library/PreferenceBundles/TetherRevUI.bundle"
prefs = root / "Library/PreferenceLoader/Preferences/TetherRev.plist"
info = plistlib.loads((bundle / "Info.plist").read_bytes())
assert info["NSPrincipalClass"] == "TetherRevController"
assert info["CFBundleExecutable"] == "TetherRevUI"
specifiers = plistlib.loads((bundle / "Root.plist").read_bytes())["items"]
assert any(row.get("label") == "Show Blue Bar" and row.get("get") == "getShowBlueBar:"
           for row in specifiers)
assert plistlib.loads(prefs.read_bytes())["entry"]["detail"] == info["NSPrincipalClass"]
PY
sha256sum "$deb"
