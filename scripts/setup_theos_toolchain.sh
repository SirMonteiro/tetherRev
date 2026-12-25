#!/bin/bash
# Configure a local Theos toolchain for TetherRev on Linux.
# Theos expects $THEOS/toolchain/linux/iphone/bin/clang; this host already has
# clang with the ARM backend, so the toolchain is a small forwarding wrapper.
set -euo pipefail
THEOS="${THEOS:-$HOME/theos}"
if [ ! -d "$THEOS" ]; then
    echo "Theos is not installed at $THEOS" >&2
    exit 1
fi
BIN="$THEOS/toolchain/linux/iphone/bin"
if [ -x "$BIN/ld" ] || [ -x "$BIN/ldid" ]; then
    echo "A real toolchain already exists at $BIN; refusing to overwrite it with compiler wrappers." >&2
    exit 1
fi
mkdir -p "$BIN"
install -m 0755 "$(dirname "$0")/../toolchain/clang" "$BIN/clang"
install -m 0755 "$(dirname "$0")/../toolchain/clang" "$BIN/clang++"
for t in cc c++ gcc g++; do
    ln -sf clang "$BIN/$t"
done
echo "Theos toolchain wrapper installed at $BIN"
"$BIN/clang" --version | head -1
