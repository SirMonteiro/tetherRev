# TetherRev test5 status

| Check                          | Result                                                                                                                                                                                             |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Live iPad 2 root cause         | SSH verification on the `iPad2,2` (iOS 9.3.5) proved `awk` and `notifyutil` are not installed on the device, causing every `awk` call in `tetherrevd` to fail with exit 127; `/usr/libexec/bootpd` holds `udp4 *.67`, and `/dev/bpf0..3` are available. |
| ARMv7 build and archive        | `~/theos` built `packages/com.tetherrev.tetherrev_1.0.2~test5-2+debug_iphoneos-arm.deb` (SHA-256 `80b3fafa5c4a9dd119ff3ad576d31e08bddcb3dc3f48ee1c422f865ce373b723`). |
| Device daemon (zero `awk`)     | Replaced all `awk` usage in `tetherrevd` with POSIX `/bin/sh` + `sed` + `grep` + `head` + `tr`, verified live on the iPad 2 (`pick_iface`, `current_gateway`, `has_lan_address`) and tested locally with `awk`/`gawk` blocked in `PATH`. |
| Netrb + MIS auth fix           | Fixed `TetherRevTweak.m` passing `NULL` for `reason` to `_NETRBClientGetGlobalServiceState`, added `[[MISManager sharedManager] authenticate]` via `WirelessModemSettings.bundle`, and added live state check + retry after boot. |
| DHCP protocol and BPF framing  | Local C fixtures cover RFC 2131 unicast/broadcast Offer, Request, ACK/NAK, renewal, INFORM, release, decline, Ethernet/IPv4/UDP framing, IPv4/UDP checksums, and rejected frames (`172.20.10.2` -> `172.20.10.3`). |
| Live iPad 2 upgrade test       | Ready to install `com.tetherrev.tetherrev_1.0.2~test5-2+debug_iphoneos-arm.deb` and verify live DHCP lease (`172.20.10.3`) and default NetworkManager Reverse WAN (`10.42.0.0/24`).               |

Start with the [use-case guide](use-cases.md).
