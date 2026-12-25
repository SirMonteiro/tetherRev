# Device services

Settings writes `net.tetherrev.tetherrev` for the mobile user. The launchd
job runs as root and reads the preferences from the mobile user's Library.
[Preference keys](settings.md).

When enabled, `tetherrevd` waits for the configured interface. Auto mode uses
`bridge100` when its sole bridge member looks like wired Ethernet. It adds
`10.43.0.2/24` as an alias and starts `tetherrevdhcp` on that interface.
The alias is removed on disable if the daemon created it. A preexisting
address is retained.

The responder offers one lease, `10.43.0.1/24`, and binds to the selected
interface. The DHCP response leaves router and DNS options absent.
The daemon retries the responder after an error, including a UDP/67 conflict.
Observe both roles with the device log and a DHCP capture on the PC.

When **Reverse WAN** is on and `10.43.0.1` answers on the link, the daemon
installs that IPv4 gateway and publishes `10.43.0.1` in configd's DNS state.
It records prior state in `/var/run/tetherrev` and restores its own changes
on disable, loss of the PC, or daemon shutdown. In LAN mode it leaves the
iPad's existing route and DNS alone. The reverse WAN path still needs
system and app validation on iOS 9.3.5.

Use `tetherrevctl status` in the iPad shell as an optional diagnostic.
See [setup and capture commands](use-cases.md).
