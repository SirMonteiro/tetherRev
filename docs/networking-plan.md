# TetherRev networking plan

The test2 package opened Settings and activated Personal Hotspot on the
iPad 2. The iPad owner reported that `bridge100` had `10.43.0.2`, but
CachyOS needed a manual `10.43.0.1` before the two peers could ping. The
test2 source only implemented DHCP from the PC to the iPad. A normal
desktop DHCP client therefore had no TetherRev server to answer it.

The same device showed a working lease with TetherMe in Wi-Fi sharing
mode. That observation shows the USB cable and CachyOS DHCP client can
carry a lease on this setup. The reported TetherMe addresses
`172.20.10.2` and `172.20.10.3` describe a separate test.

## Phase 1. Ship one DHCP direction and preserve Settings

The test3 package starts an iPad-side DHCP responder after the USB
bridge has `10.43.0.2/24`. Its single PC lease is `10.43.0.1/24`. The
lease has no router or DNS option. The PC keeps its existing default
route and DNS. The base link stays native Ethernet and supports both
TCP and UDP. The host helper no longer starts a DHCP server.

Build with the confirmed test2 method at `~/theos`, using ARMv7, the
iPhoneOS 11.4 SDK, the iOS 7.0 deployment target, and the existing
PreferenceLoader bundle. **Show Blue Bar** defaults on. SpringBoard
keeps control of when it appears and the switch controls whether the
native hotspot assertion is shown while TetherRev is enabled.

Accept this phase after a clean install or upgrade, Settings navigation,
a DHCP lease without a PC helper, bidirectional TCP and UDP, unplug and
replug, and an off/on cycle. Verify the blue bar with a connected
client and check that the setting does not change traffic. If a second
DHCP service already owns the iPad port, collect its runtime status and
trace the native MIS and bootpd relationship before changing their
configuration. Keep the tests on this device and USB interface.

## Phase 2. Verify reverse WAN with real system reachability

Test two PC gateway choices. NetworkManager shared mode needs one profile
setup and can reconnect on its own. The host helper can manage forwarding,
NAT and DNS with its own lifecycle. Both should route packets at layer 3
over the same USB interface.

The current device WAN mode sets a default IPv4 route and publishes DNS
through configd when the PC answers on the local subnet. Verify DNS,
IPv4 HTTPS from Safari and another app, direct TCP, UDP and QUIC with
Wi-Fi disabled. Include a reconnect after sleep and confirm that turning
WAN off restores the prior route and resolver.

Measure `SCNetworkReachability` flags and the iOS system route before
adding any app compatibility code. If the kernel route works but
configd or apps omit the USB service, implement a scoped
SystemConfiguration service for the bridge. Publish interface, router
and DNS state together while the gateway is available. Remove the
service on disconnect and leave other interface state intact.
TetherBack's [architecture notes](../../tetherBack/docs/architecture.md)
identify system consumers to test, including mDNSResponder and
nsurlsessiond.

For IPv6, start by testing existing link-local communication. Add only a
local prefix if there is a concrete LAN use case. Route external IPv6
after the PC has a suitable upstream prefix and the iPad receives
consistent route and DNS state.

## Phase 3. Add optional TetherBack-style services

| Capability | Work and acceptance check |
| --- | --- |
| Explicit HTTP proxy | Use `10.43.0.1:8080`. Verify plain HTTP and HTTPS CONNECT with an opted-in client. |
| Image and content transforms | Exercise the existing host rewrite, resize and adblock options with fixtures. Verify content type, dimensions and encodings on the iPad. |
| System proxy setup | Connect **Use host proxy** to a scoped system proxy or PAC entry. Apply it only while the configured proxy is reachable. Verify restore on disable and disconnect. |
| DNS | Verify ordinary UDP and TCP DNS, retries and large answers. Add filtered DNS, configurable upstreams and opt-in AAAA handling after the basic resolver works. |
| Legacy HTTPS compatibility | Plan explicit trust setup and removal with the operator and verify certificate validation on both sides. Keep CONNECT and direct HTTPS as supported modes; applications with their own trust constraints may need to stay direct. |
| Direct UDP and QUIC | Verify the exact clients and destinations on the native interface, including traffic that does not use the proxy. The HTTP proxy cannot change content inside direct QUIC sessions. |
| Access over the same Wi-Fi LAN | Scope the optional listener to an explicitly selected local address and restrict eligible clients. Verify that Wi-Fi and USB clients can use the same configured service without exposing an open proxy. |

The [use-case guide](use-cases.md) gives steps for the modes that can be
tested with the current code. The [status page](status.md) tracks what has
actually passed on the deployment target.
