#!/bin/bash
# Build host + device binaries + .deb. Device binaries are optional: if the
# linker for armv7 Mach-O is unavailable, the shell/plist package still builds.
set -euo pipefail
cd "$(dirname "$0")/.."

go build ./...
if [ -x scripts/build_device.sh ]; then
    if ! ./scripts/build_device.sh; then
        echo "warning: device dylibs were not built; packaging shell/plist only" >&2
    fi
fi
./scripts/package_deb.sh
