# Device services

Settings writes `net.tetherrev.tetherrev` for the mobile user. The launchd
job runs as root and reads the preferences from the mobile user's Library.
[Preference keys](settings.md).

When enabled in LAN mode (**Reverse WAN** off), `tetherrevd` waits for the
configured interface (`bridge100` in `auto` mode) to be `UP` and `RUNNING`.
Cydia's iOS 9 `ifconfig` does not display bridge `member:` lines, so
`tetherrevd` accepts a `bridge100` that is `UP` and `RUNNING` without
requiring `member:` output, while still enforcing a single wired `en[1-9]*`
member if `member:` lines are present. It adds `172.20.10.2/24` as an alias
and starts `tetherrevdhcp` on that interface. The alias is removed on disable
or mode switch if the daemon created it. A preexisting address is retained.

The DHCP responder offers one lease, `172.20.10.3/24`, with server ID
`172.20.10.2` and omits router and DNS options so the PC keeps its existing
Internet route and resolver. `tetherrevdhcp` attaches to `/dev/bpf*` on the
selected interface so it does not collide with `com.apple.bootpd` holding
UDP port 67 and sends RFC 2131 Ethernet/IPv4/UDP replies directly without
Darwin broadcast rewriting or missing-ARP failures. If BPF is unavailable,
it falls back to a UDP/67 socket bound to the interface.

When **Reverse WAN** is on, `tetherrevd` stops `tetherrevdhcp`, removes its
owned `172.20.10.2` LAN alias, and runs `ipconfig set <iface> DHCP` so iOS
obtains a lease from the PC's default NetworkManager shared profile
(`10.42.0.0/24` or any `10.42.x.0/24` NetworkManager allocates) or the
optional `tetherrev --wan` host helper (`10.42.0.1` / `10.42.0.2`). Once the
lease supplies a router and DNS, `tetherrevd` saves the prior default route
and `State:/Network/Global/DNS` under `/var/run/tetherrev`, installs the
leased default route and DNS, and restores its own changes on mode switch,
disable, disconnect, or daemon shutdown.

Use `tetherrevctl status` in the iPad shell as an optional diagnostic.
See [setup and capture commands](use-cases.md).
