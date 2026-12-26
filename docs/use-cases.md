# Use TetherRev over USB

These steps are for iOS 9.3.5 and a NetworkManager-managed CachyOS host.
Install or upgrade the ARMv7 package built with `~/theos`, let Cydia respring,
then open **Settings → TetherRev**.

As of `1.0.2~test6`, `TetherRev.dylib` injects CoreTelephony entitlement and
PDP hooks directly into `misd` while **Enable TetherRev** is on, and requests
`MISManager` authentication automatically so Personal Hotspot can start
without needing TetherMe. When **Enable TetherRev** is off, all `misd` hooks
pass straight through to Apple's originals.

## Local IPv4 LAN

1. Connect the unlocked iPad and accept the trust prompt if it appears.
2. Turn **Reverse WAN** off. Leave **USB interface** on `auto` (or `bridge100`).
3. Turn **Enable TetherRev** on. Set **Show Blue Bar** to your preference.
4. Keep CachyOS's USB Ethernet connection on its default **Automatic (DHCP)**
   NetworkManager profile. No host helper is needed.

| Endpoint | Address |
| --- | --- |
| iPad USB bridge and BPF DHCP server | `172.20.10.2/24` |
| PC USB Ethernet DHCP lease | `172.20.10.3/24` |

Verify on CachyOS:

```sh
USB_IF=enp2s0f0u3c4i2
ip -4 address show dev "$USB_IF"
ip -4 route get 172.20.10.2
ping -I "$USB_IF" -c 3 172.20.10.2
```

## Reverse WAN with default NetworkManager shared mode

No custom `10.43.0.0/24` profile is needed.

1. On CachyOS, set the USB Ethernet connection's IPv4 method to **Shared to
   other computers** using NetworkManager's default settings (NetworkManager
   allocates `10.42.0.1/24` or another `10.42.x.0/24` subnet, runs dnsmasq
   DHCP/DNS, and enables NAT).
2. On the iPad, enable **Reverse WAN** and leave **Enable TetherRev** on.
   `tetherrevd` stops `tetherrevdhcp`, drops its `172.20.10.2` alias, runs
   `ipconfig set bridge100 DHCP`, and applies the leased router and DNS.
3. With iPad Wi-Fi disconnected, test Safari or another app.
4. To return to LAN-only mode, turn **Reverse WAN** off on the iPad and switch
   CachyOS back to **Automatic (DHCP)**.

## Optional HTTP proxy on top of Reverse WAN

When NetworkManager's **Shared to other computers** Reverse WAN is already
working, run `tetherrev` in `--proxy-only` mode (no `sudo` needed; it reuses
the live `10.42.0.1` address without conflicting on DHCP port 67 or DNS port 53):

```sh
cd tetherRev
go build -o build/tetherrev ./cmd/tetherrev
./build/tetherrev --proxy-only --adblock --max-image 1024 --rewrite
```

Verify from the iPad or CachyOS:
- Status JSON: `http://10.42.0.1:8081/`
- Explicit HTTP proxy: `10.42.0.1:8080` (see [host.md](host.md) for all flags
  and standalone `--wan` mode when NetworkManager Shared is not used).

## Diagnose a missing lease

1. Check for **LOWER_UP** on `$USB_IF` on CachyOS.
2. Check `ifconfig bridge100` on the iPad for `172.20.10.2` (LAN) or
   `10.42.x.y` (Reverse WAN).
3. Watch `idevicesyslog --syslog-relay | grep -iE 'TetherRev|tetherrev|misd'`
   for `[TetherRev] misd hooks installed`, `bridge100 BPF, lease 172.20.10.3/24`,
   and `bridge100 sent DHCP OFFER/ACK via bpf`.
