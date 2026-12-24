# TetherRev implementation state

## Done

- `tetherRev/go.mod`, `cmd/tetherrev`, `internal/{hostnet,dhcpsrv,dnssrv,proxy}`.
- Host builds and `go test ./...` passes.
- Local Cydia package builds with `scripts/package_deb.sh`.
- `dist/com.tetherrev.tetherrev_1.0.0_iphoneos-arm.deb` produced and
  structure-verified (`ar t`, control, data tar).
- Device package is shell + plist only:
  - `/usr/bin/tetherrevd` with route/DNS backup and restore.
  - `/usr/bin/tetherrevctl`.
  - PreferenceLoader `TetherRev.plist`.
  - LaunchDaemon `com.tetherrev.tetherrevd.plist`.
- GitHub Actions `.github/workflows/build.yml` builds host binaries and the
  `.deb`, and publishes both on `v*` tags.

## Not done / next

- Live install on the iPad 2 and host smoke test with the actual NCM interface.
- Optional proxy pipeline is scaffolded (HTTP/CONNECT) but does not yet include
  image conversion, rewriting, or adblock transforms from TetherBack.
- Certificate handling is a toggle placeholder; no CA generation/install yet.
- Device DHCP is host-side only; the static fallback in `tetherrevd` is
  `ifconfig + route`, not a DHCP server.
- No GitHub repo is pushed yet.
