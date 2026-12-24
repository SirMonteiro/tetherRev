#!/bin/bash
# Quick sanity check for the generated .deb.
set -euo pipefail
cd "$(dirname "$0")/.."

deb=$(ls -1t dist/*.deb | head -1)
echo "== $deb"
ar t "$deb"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
( cd "$tmp" && ar x "$OLDPWD/$deb" )
echo "== control"
tar -xOzf "$tmp/control.tar.gz" ./control
echo "== data"
tar -tzf "$tmp/data.tar.gz"
echo "== sizes"
du -h "$deb"
sha256sum "$deb"
