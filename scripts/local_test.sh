#!/bin/bash
# Local preflight for the TetherRev host on Linux.
set -euo pipefail
cd "$(dirname "$0")/.."

iface="${1:-}"
args=(--no-wan)
[ -n "$iface" ] && args=(--iface "$iface" "${args[@]}")

echo "== building host"
go build -o build/tetherrev ./cmd/tetherrev

echo "== starting TetherRev (LAN only, no NAT)"
exec sudo ./build/tetherrev "${args[@]}"
