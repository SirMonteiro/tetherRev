# Use TetherRev over USB

These steps are for iOS 9.3.5 and a NetworkManager-managed CachyOS host.
Install or upgrade the ARMv7 package built with [Theos](linux-theos-toolchain.md),
let Cydia respring, then open **Settings → TetherRev**.

If TetherMe is also installed, its `misd` hook helps bring up `bridge100`
and `en1` carrier on this iPad. Keep TetherMe's own **Personal Hotspot** and
**Override Data Source** off while testing TetherRev so `com.apple.bootpd`
does not hand out a competing gateway lease. `tetherrevdhcp` uses BPF on
`bridge100` so an idle `com.apple.bootpd` bound to UDP/67 does not block it.

## Local IPv4 LAN

1. Connect the unlocked iPad and accept the trust prompt if it appears.
2. Turn **Reverse WAN** off. Leave **USB interface** on `auto`.
3. Turn **Enable TetherRev** on. Set **Show Blue Bar** to your preference.
4. Keep the PC's USB Ethernet connection on its default **Automatic (DHCP)**
   NetworkManager profile. TetherRev does not need to run on the PC for this
   mode.

| Endpoint | Address |
| --- | --- |
| iPad USB bridge and DHCP server | `172.20.10.2/24` |
| PC USB Ethernet DHCP lease | `172.20.10.3/24` |

Compare the actual USB interface name with `ip -brief link`. On the test
workstation it was `enp2s0f0u3c4i2`. These commands verify the setup without
changing it.

```sh
USB_IF=enp2s0f0u3c4i2
ip -4 address show dev "$USB_IF"
ip -4 route get 172.20.10.2
ping -I "$USB_IF" -c 3 172.20.10.2
```

Check TCP and UDP with the [bound-address socket probe](../../docs/usb-lan-probe.py)
or services you own. The capture should show the traffic on `$USB_IF`.

## Reverse WAN with default NetworkManager shared mode

No custom `10.43.0.0/24` profile is needed.

1. On CachyOS, set the USB Ethernet connection's IPv4 method to **Shared to
   other computers** using NetworkManager's default settings (no custom IP
   address required; NetworkManager allocates `10.42.0.1/24` or another
   available `10.42.x.0/24` subnet, runs dnsmasq DHCP/DNS, and enables NAT).
2. On the iPad, enable **Reverse WAN** and leave **Enable TetherRev** on.
   `tetherrevd` stops the iPad DHCP server, drops its `172.20.10.2` alias,
   runs `ipconfig set bridge100 DHCP`, and applies the leased router and DNS
   automatically.
3. With iPad Wi-Fi disconnected, open a site in Safari, then test another
   app. From an iPad shell, check `ifconfig bridge100`, `route -n get default`,
   and `scutil --dns`.
4. To return to LAN-only mode, turn **Reverse WAN** off on the iPad and
   switch the PC's USB Ethernet profile back to **Automatic (DHCP)**.
   `tetherrevd` releases the DHCP client (`ipconfig set bridge100 NONE`),
   restores the prior default route and DNS, and resumes `172.20.10.2` LAN
   DHCP.

## Reverse WAN with the optional host helper

Use the helper instead of NetworkManager's shared profile when you want the
built-in DNS forwarder or optional HTTP proxy. Leave NetworkManager's shared
profile inactive on `$USB_IF` so both DHCP servers do not run together.

```sh
cd tetherRev
go build -o build/tetherrev ./cmd/tetherrev
sudo ./build/tetherrev --iface enp2s0f0u3c4i2 --wan
```

Enable **Reverse WAN** on the iPad. The helper assigns `10.42.0.1/24` to
`$USB_IF`, serves DHCP (`10.42.0.2/24`, router and DNS `10.42.0.1`), runs
DNS on `10.42.0.1:53`, and attaches IPv4 NAT via the host upstream.

For optional HTTP image conversion or content filtering, start the helper
with the additional flags below and point a proxy-aware client to
`10.42.0.1:8080`.

```sh
sudo ./build/tetherrev --iface enp2s0f0u3c4i2 --wan \
  --proxy --rewrite --adblock --max-image 1024
```

When finished, turn **Reverse WAN** off, then press Ctrl-C on the PC. If it
exits abnormally, run `sudo ./build/tetherrev --cleanup`.

## Diagnose a missing lease

1. Check for **LOWER_UP** on the PC's USB interface.
2. On the iPad, check `ifconfig bridge100` for `172.20.10.2` (LAN mode) or a
   `10.42.x.y` lease (Reverse WAN mode), and watch `tetherrevd` and
   `tetherrevdhcp` in `idevicesyslog`.
3. Capture DHCP on CachyOS:

```sh
sudo tcpdump -ni "$USB_IF" -vv 'udp port 67 or udp port 68'
```

In LAN mode, expect `tetherrevdhcp: bridge100 BPF, lease 172.20.10.3/24` in
syslog and Discover, Offer, Request, and ACK on the wire with server
`172.20.10.2` and lease `172.20.10.3`.
