# Use TetherRev over USB

These steps are for iOS 9.3.5 and a NetworkManager-managed CachyOS host.
Install the ARMv7 package built with [Theos](linux-theos-toolchain.md), let
Cydia respring, then open **Settings → TetherRev**. Keep only one hotspot
tweak active during the test.

## Local IPv4 LAN

1. Connect the unlocked iPad and accept the trust prompt if it appears.
2. Turn **Reverse WAN** off. Leave **USB interface** on `auto`.
3. Turn **Enable TetherRev** on. Set **Show Blue Bar** to your preference.
4. Wait for the PC's wired connection to activate. With an ordinary
   automatic IPv4 profile, NetworkManager should accept the lease from
   the iPad. TetherRev does not need to run on the PC for this mode.

| Endpoint | Address |
| --- | --- |
| iPad USB bridge and DHCP server | `10.43.0.2/24` |
| PC USB Ethernet DHCP lease | `10.43.0.1/24` |

Compare the actual USB interface name with `ip -brief link`. On the test
workstation it was `enp2s0f0u3c4i2`. These commands verify the setup without
changing it.

```sh
USB_IF=enp2s0f0u3c4i2
ip -4 address show dev "$USB_IF"
ip -4 route get 10.43.0.2
ping -I "$USB_IF" -c 3 10.43.0.2
```

Check TCP and UDP with the [bound-address socket probe](../../docs/usb-lan-probe.py)
or services you own. The capture should show the traffic on `$USB_IF`.
If both systems already have IPv6 link-local addresses, test those with
interface scope, for example `ping -6 'fe80::PEER%enp2s0f0u3c4i2'` using
the actual peer address. The package provisions IPv4. IPv6 address
advertisements, routing, and DNS remain separate work.

## Reverse WAN with NetworkManager

The local mode lets each endpoint reach the other. Internet access also
requires the PC to forward traffic from the USB interface to its upstream
connection. NetworkManager can own that configuration without a running
TetherRev binary. It needs a one-time profile.

1. Leave **Reverse WAN** off on the iPad while configuring CachyOS.
2. In the PC's connection editor, create an Ethernet profile for the iPad
   USB interface. Set IPv4 to **Shared to other computers** and enter
   `10.43.0.1/24` as its address. Enable automatic connection for this
   profile if you want it to run again when you reconnect. Alternatively
   create the profile in a normal host terminal with these commands.

```sh
USB_IF=enp2s0f0u3c4i2
sudo nmcli connection add type ethernet ifname "$USB_IF" \
  con-name tetherrev-wan connection.autoconnect yes \
  ipv4.method shared ipv4.addresses 10.43.0.1/24 ipv6.method link-local
sudo nmcli connection up tetherrev-wan
```

3. On the iPad, enable **Reverse WAN** and leave **Enable TetherRev** on.
4. With iPad Wi-Fi disconnected, open a site in Safari, then test another
   app. From an iPad shell, when available, check `route -n get default`
   for gateway `10.43.0.1` and inspect the current DNS with `scutil --dns`.
5. To return to DHCP-only LAN, turn **Reverse WAN** off first. Then switch
   the PC back to its automatic IPv4 profile. Disable autoconnect on
   `tetherrev-wan` if you want the automatic profile to win on reconnect.

The shared profile gives the PC a static USB address and lets NetworkManager
manage NAT and DNS. NetworkManager can also run its own DHCP server under
this profile. The iPad uses its static `10.43.0.2` alias and the PC uses its
static `10.43.0.1`, so neither requests a lease in this mode. Keep other
clients off this link. [NetworkManager settings reference](https://networkmanager.pages.freedesktop.org/NetworkManager/NetworkManager/nm-settings-nmcli.html).

## Reverse WAN with the host helper

Use the helper instead of the shared profile when you want the built-in DNS
forwarder or optional HTTP proxy. Activate an automatic IPv4 profile on the
PC's USB interface and keep the PC's normal Internet connection active.

```sh
cd tetherRev
go build -o build/tetherrev ./cmd/tetherrev
sudo ./build/tetherrev --iface enp2s0f0u3c4i2 --wan
```

Enable **Reverse WAN** on the iPad. The helper attaches forwarding to the PC
upstream. Its DNS listener uses `10.43.0.1:53`. TCP and UDP run over the USB
network interface. For QUIC, test an app that supports QUIC on this iOS
version and look for outbound and return UDP traffic, usually on port 443.
A page load alone cannot prove QUIC because the client can fall back to TCP.

For optional HTTP image conversion or content filtering, start the helper
with the additional flags below. Configure a proxy-aware client explicitly
to use `10.43.0.1:8080`. The test3 **Use host proxy** preference does not
configure iOS system-wide proxy state.

```sh
sudo ./build/tetherrev --iface enp2s0f0u3c4i2 --wan \
  --proxy --rewrite --adblock --max-image 1024
```

Direct connections and UDP stay on the network path. HTTPS CONNECT forwards
encrypted sessions, so image conversion and rewriting apply to eligible
plain HTTP responses. Certificate management and automatic iOS proxy
configuration are planned. Read the [host reference](host.md) and
[feature plan](networking-plan.md).

When finished, turn **Reverse WAN** off, then press Ctrl-C on the PC.
The helper removes the changes it owns. If it exits abnormally, run
`sudo ./build/tetherrev --cleanup` before starting it again.

## Diagnose a missing lease

1. Check for **LOWER_UP** on the PC's USB interface. If it is missing, verify
   pairing and hotspot state before looking at DHCP.
2. Check that the PC's active USB profile uses **Automatic (DHCP)** and
   has no stale manual address left by test2. Neither shared-profile WAN
   nor manual host addressing is a DHCP test.
3. Verify `10.43.0.2/24` on the iPad's `bridge100` with `ifconfig bridge100`.
   Auto mode waits for that bridge to have a single wired-looking member.
   Use the **USB interface** override only for an interface whose role
   you have confirmed. Keep hotspot Wi-Fi and Bluetooth clients disconnected.
4. Capture DHCP in a normal CachyOS terminal and toggle TetherRev off and on.

```sh
sudo tcpdump -ni "$USB_IF" -vv 'udp port 67 or udp port 68'
```

Expect Discover, Offer, Request, and ACK. The Offer and ACK should identify
`10.43.0.2` as server and give `10.43.0.1` as the lease. If you see Discover
only, watch the iPad's `tetherrevd` and `tetherrevdhcp` logs with
`idevicesyslog` from CachyOS or the iPad's console. A bind failure on UDP 67
points to another DHCP service on the iPad. Record the bridge membership,
the bind error, and any competing DHCP offer before changing system services.

For missing iPad Internet access, first confirm local traffic works and
the PC's shared profile or helper has forwarding and DNS active. Some old
apps have their own reachability assumptions or cannot negotiate current TLS.
Use the failure to distinguish default route, DNS, application reachability,
and TLS before changing the transport.
