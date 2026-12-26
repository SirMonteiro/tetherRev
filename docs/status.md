# TetherRev test6 status

| Check                                   | Result                                                                                                                                                                                                    |
| --------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Test5 live verification on iPad 2       | Confirmed `bridge100` receives `172.20.10.2/24`, Reverse WAN works with default NetworkManager shared (`10.42.0.0/24`), and PC DHCP Requests arrive on `bridge100`.                                       |
| BPF DHCP root cause (Task 1)            | Darwin XNU `bsd/net/bpf.c` sets `bh_hdrlen = 18` (`SIZEOF_BPF_HDR`) for Ethernet (`18 + 14 = 32` alignment), while ARMv7 `sizeof(struct bpf_hdr)` pads to `20`, causing `test5` to drop every BPF frame.  |
| Fixed BPF DHCP + tests (Task 1)         | `TetherRevDHCP.c` now parses `bh_hdrlen` against `BPF_HDR_MIN_SIZE = 18` with `BIOCSHDRCMPLT=1` and `LOG_NOTICE` reply logs; `TetherRevDHCPTest.c` tests multi-packet 18-byte Darwin BPF buffers.         |
| Standalone `misd` hooks (Task 2)        | Disassembled live iOS 9.3.5 `/usr/libexec/misd` CoreTelephony call sites; added `misd` to `TetherRev.plist`, removed `UIKit` link from `TetherRev.dylib`, and hooked 10 `_CTServerConnection*` calls.     |
| Host `--proxy-only` + bugfixes (Task 3) | Fixed nil `ReverseProxy.Director` panic, added HTTPS `CONNECT` adblock, added `--proxy-only` (no `sudo`, auto-binds live `10.42.0.1` without touching NM DHCP/DNS/NAT), and added `proxy_test.go`.        |
| ARMv7 build and archive                 | `~/theos` built `packages/com.tetherrev.tetherrev_1.0.2~test6-1+debug_iphoneos-arm.deb` (SHA-256 `4f047b4481b0aba381a0d87a33cb40f449956eb79fd76c04ab6f62fb94544b06`).                                      |

See [use-cases.md](use-cases.md) and [host.md](host.md).
