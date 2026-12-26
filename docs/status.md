# TetherRev test7 status

| Check                                   | Result                                                                                                                                                                                                 |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Live iPad 2 LAN DHCP and Reverse WAN    | Confirmed working on `iPad2,2` (iOS 9.3.5) and CachyOS with `1.0.2~test6-1+debug`: BPF DHCP assigns `172.20.10.2` / `172.20.10.3`, and default NetworkManager Shared Reverse WAN (`10.42.0.0/24`) works. |
| System host proxy wiring (test7)        | Wired the **Use host proxy** (`Proxy`) preference end-to-end: `tetherrevdhcp --preferences` emits `Proxy`, `--probe <host> 8080` checks TCP reachability, and `tetherrevd` manages `State:/Network/Global/Proxies` plus `com.apple.system.config.network_change` with automatic restore when the host proxy stops. |
| Host proxy observability (test7)        | Added per-request stdout logs (`[proxy] GET/CONNECT/ADBLOCK/RESIZE`) and atomic request/connect/blocked/resized counters on `http://<host>:8081/`.                                                     |
| GitHub README                           | Rewrote [README.md](../README.md) covering architecture, BPF DHCP rationale, LAN, Reverse WAN, `--proxy-only`, CLI controls, build steps, and current limits.                                          |
| Local test suite                        | C DHCP/BPF tests, Python daemon smoke test (including proxy probe/apply/restore with `awk` blocked), and `go test -race ./...` (including `proxy` stats) all passed.                                   |
| ARMv7 test7 `.deb` build                | Pending host build (`cd tetherRev && THEOS=$HOME/theos ./scripts/release_local.sh`); `/home/gabriel/theos` was not mounted inside the restarted agent sandbox.                                          |

See [README.md](../README.md), [use-cases.md](use-cases.md), and [host.md](host.md).
