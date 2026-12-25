#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

export THEOS="${THEOS:-$HOME/theos}"
export PATH="$THEOS/toolchain/linux/iphone/bin:$THEOS/bin:$PATH"
make package
./scripts/verify_deb.sh
