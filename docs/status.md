# TetherRev test4 status

| Check                          | Result                                                                                                                                                                                             |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Test3 root cause               | Live iPad 2 syslog and `ifconfig bridge100` showed Cydia `network-cmds` `ifconfig` omits `member:` lines, stalling `tetherrevd` before assigning an IP or starting `tetherrevdhcp`, while `misd` also triggers `com.apple.bootpd`. |
| ARMv7 build and archive        | `~/theos` built `packages/com.tetherrev.tetherrev_1.0.2~test4-1+debug_iphoneos-arm.deb`. The package verifier checks architecture, Mach-O signatures, Settings coordinates, and maintainer scripts. |
| DHCP protocol and BPF framing  | Local C fixtures cover RFC 2131 unicast/broadcast Offer, Request, ACK/NAK, renewal, INFORM, release, decline, Ethernet/IPv4/UDP framing, IPv4/UDP checksums, and rejected frames (`172.20.10.2` -> `172.20.10.3`). |
| Device daemon                  | Local fixture exercises real iOS 9 memberless `bridge100` LAN startup, LAN -> Reverse WAN (`ipconfig set bridge100 DHCP` on `10.42.0.1` and `10.42.1.1`), restore to `192.168.1.1`, and mixed-member guard. |
| Host helper                    | Go race tests cover `dhcpsrv` (`10.42.0.1` -> `10.42.0.2`), loopback DNS, interface selection, static-address ownership, and NAT rollback.                                                         |
| Live iPad 2 LAN and WAN        | Pending install of `1.0.2~test4-1+debug` on the iPad 2. Verify BPF DHCP lease (`172.20.10.3`) in LAN mode and default NetworkManager shared (`10.42.0.0/24`) in Reverse WAN mode.                  |
| System proxy parity            | Explicit host HTTP proxy runs at `10.42.0.1:8080` in WAN mode. Automatic iOS system configuration remains in the [networking plan](networking-plan.md).                                            |

Start with the [use-case guide](use-cases.md).
