# CachyOS host helper

For the local LAN, run NetworkManager in automatic IPv4 mode on the USB
interface. The iPad supplies the PC's address and subnet mask. See the
[setup guide](use-cases.md).

The optional `tetherrev` binary runs as root for reverse WAN. It uses the
existing `10.43.0.1/24` address when present and adds that address if
necessary. It can enable IPv4 forwarding and apply NAT from the USB
subnet to the active upstream. Use `--iface IFACE` when multiple USB
Ethernet interfaces are attached. Do not run the helper while a
NetworkManager shared profile manages the same interface.

| Listener | Purpose |
| --- | --- |
| `10.43.0.1:53` TCP and UDP | WAN DNS forwarder using the host's `/etc/resolv.conf` |
| `10.43.0.1:8080` TCP | Optional explicit HTTP proxy |
| `10.43.0.1:8081` TCP | Status |

Start the optional proxy with `--proxy`,
`--rewrite`, `--adblock`, and `--max-image`. HTTP CONNECT passes the
encrypted session through. Direct applications use regular IPv4 routing,
including UDP. The proxy handles traffic from clients configured to use it.

Press Ctrl-C to stop the helper. It releases the forwarding rules and
address it owns. Use `sudo ./build/tetherrev --status` to inspect the saved
state and `sudo ./build/tetherrev --cleanup` after an unexpected exit.
The saved state lives at `/run/tetherrev/host.json`.
