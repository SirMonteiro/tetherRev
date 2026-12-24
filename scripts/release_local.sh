#!/bin/bash
# Rebuild the TetherRev .deb and verify it.
set -euo pipefail
cd "$(dirname "$0")/.."

./scripts/package_deb.sh
./scripts/verify_deb.sh
