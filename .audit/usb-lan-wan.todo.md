# TetherRev USB LAN and reverse WAN

- [x] Read the principles in poteto-mode.
- [x] Diagnose test3 silence from live iPad 2 syslog, `ifconfig bridge100`, and CachyOS `tcpdump`.
- [x] Switch `tetherrevdhcp` to BPF (`/dev/bpf*`) with RFC 2131 framing on `172.20.10.2` -> `172.20.10.3/24` (with UDP/67 fallback).
- [x] Fix `tetherrevd` for memberless iOS 9 `ifconfig bridge100` and implement `ipconfig set bridge100 DHCP` Reverse WAN for default NetworkManager shared mode (`10.42.0.0/24`).
- [x] Align Go host helper (`cmd/tetherrev`, `internal/dhcpsrv`) to `10.42.0.1` / `10.42.0.2` in WAN mode and `172.20.10.3` / `172.20.10.2` in LAN mode.
- [x] Verify C DHCP/BPF tests, daemon lifecycle smoke test, and Go `-race` tests.
- [x] Build `com.tetherrev.tetherrev_1.0.2~test4-1+debug_iphoneos-arm.deb` with `~/theos` and verify archive contents and signatures.
- [ ] Live verification on iPad 2 (`1.0.2~test4-1+debug`). Local shell has no usbmuxd socket, NM D-Bus, or CAP_NET_ADMIN.
