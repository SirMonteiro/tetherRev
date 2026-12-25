# TetherRev test3 status

| Check                          | Result                                                                                                                                                   |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Test2 Settings and USB carrier | The iPad owner confirmed that Settings opened and Personal Hotspot exposed `bridge100` with `10.43.0.2`.                                                 |
| ARMv7 build and archive        | `~/theos` built the test3 tweak, preference bundle, and DHCP executable. The package verifier checks architecture, signatures, and Settings coordinates. |
| DHCP protocol                  | Local C fixtures cover address offer, selection, ACK and NAK, renew, INFORM, release, decline, and rejected packets.                                     |
| Device daemon                  | A local fixture exercises enable, disable, re-enable, and waiting on a mixed bridge. LAN mode leaves the route and resolver alone.                       |
| Host helper                    | Go race tests cover loopback DNS, interface selection, static-address ownership, and injected failures in NAT setup.                                     |
| iPad DHCP and blue bar         | Live test3 verification pending. Confirm the bridge has one wired member, UDP/67 is available, and CachyOS can acquire its lease.                        |
| Reverse WAN and QUIC           | Live testing pending with iPad Wi-Fi off, through both NetworkManager shared mode and the host helper.                                                   |
| System proxy parity            | The explicit host HTTP proxy exists. iOS system configuration and full compatibility work are in the [networking plan](networking-plan.md).              |

Start with the [use-case guide](use-cases.md). A DHCP packet capture and
iPad system log identify whether a failed lease comes from the bridge,
the UDP bind, or an unexpected DHCP reply.
