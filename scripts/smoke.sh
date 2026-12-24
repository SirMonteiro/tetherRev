#!/bin/bash
# Host-side smoke test: configure the USB interface, print status, clean up.
# Requires root and a connected device whose NCM interface is present.
set -euo pipefail
cd "$(dirname "$0")/.."

go build -o build/tetherrev ./cmd/tetherrev
iface="${1:-}"
args=()
[ -n "$iface" ] && args=(--iface "$iface")

echo "== configure (WAN off)"
sudo ./build/tetherrev "${args[@]}" --no-wan &
pid=$!
sleep 3
echo "== status"
sudo ./build/tetherrev --status || true
echo "== host address"
ip -4 addr show "${iface:-$(awk -F= '/^iface=/{print $2}' /tmp/tetherrev-state.json 2>/dev/null)}" 2>/dev/null || true
echo "== stopping"
kill -TERM "$pid" 2>/dev/null || true
wait "$pid" 2>/dev/null || true
echo "== cleanup"
sudo ./build/tetherrev --cleanup 2>/dev/null || true
