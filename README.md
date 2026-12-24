# TetherRev

**TetherRev** is a free, open-source Cydia/PreferenceLoader package for legacy jailbroken iOS devices. It turns the USB CDC-NCM Ethernet link into a normal IPv4 LAN and can optionally reverse-tether internet access from your computer. No license, no account, no proxy required for the base path.

For the iPad 2 + CachyOS setup this was built against, the result is:

- device gets `10.43.0.2/24` on its USB Ethernet interface,
- host gets `10.43.0.1/24`,
- DHCP and DNS are served by the host at `10.43.0.1`,
- TCP, UDP, and QUIC work normally,
- WAN access is optional and implemented with host `iptables` NAT,
- WAN-off is a plain LAN with no default route on the device.

## Why another reverse-tether tool?

TetherBack is a great compatibility layer for iOS 3-9, but it transports traffic through a user-space multiplexer and configd proxy. That is ideal for proxy-aware legacy apps, but it cannot carry QUIC end-to-end and requires an HTTP/SOCKS proxy plus a MobileSubstrate tweak.

TetherRev starts from the kernel interface that already exists on the device. The host assigns an address and runs DHCP; the device just brings the interface up. That gives a standard stack with no proxy in the data path.

TetherMe was used as a reference for the Settings integration and Netrb-side behavior. TetherRev contains no license verification and no TetherMe code.

## Package contents

```text
/usr/bin/tetherrevd                              LaunchDaemon shell daemon
/usr/bin/tetherrevctl                            CLI for toggles/status
/Library/LaunchDaemons/com.tetherrev.tetherrevd.plist
/Library/PreferenceLoader/Preferences/TetherRev.plist   Settings pane
/var/mobile/Media/TetherRev/                      state, logs, route/DNS backups
```

## Settings toggles

- **Enable TetherRev** — starts the daemon and configures the USB interface.
- **Reverse WAN** — installs a default route to `10.43.0.1`. Turn this off for LAN-only operation.
- **USB interface** — `auto` or a fixed `en*` name.
- **Use host proxy** — optional; enables the host HTTP proxy for image conversion, rewriting, and ad blocking.
- **Image conversion** / **Certificate handling** — reserved for the optional host proxy.

The daemon is started by launchd and polls the preference domain `net.tetherrev.tetherrev`.

## Host

```sh
go build -o build/tetherrev ./cmd/tetherrev
sudo ./build/tetherrev                 # WAN on
sudo ./build/tetherrev --no-wan        # LAN only
sudo ./build/tetherrev --proxy         # optional HTTP proxy at 10.43.0.1:8080
```

The host finds the USB interface automatically (ipheth / cdc_ncm / cdc_ether) or accepts `--iface`.

Host requirements:

- Linux with `ip`, `iptables`, and `sysctl`
- root, because the host adds an address, starts DHCP on port 67, and (optionally) changes NAT

`tetherrev --status` and `tetherrev --cleanup` are provided for scripting.

## Device requirements

- Jailbroken rootful iOS 7-9 (`armv7` / `armv7s` tested target: iPad 2, iOS 9.3.5)
- PreferenceLoader for the Settings pane
- A USB Ethernet interface exposed by iOS (`en2`, `en3`, or similar)

The base package is pure shell and plist, so it does **not** need an iPhoneOS SDK or a binary tweak. That keeps the install reversible and license-free.

## Install

Build the package:

```sh
./scripts/package_deb.sh
```

Then install `dist/com.tetherrev.tetherrev_1.0.0_iphoneos-arm.deb` with Cydia, Filza, or:

```sh
dpkg -i dist/com.tetherrev.tetherrev_1.0.0_iphoneos-arm.deb
```

## Local test

```sh
./scripts/local_test.sh enp2s0f0u3c4i2
```

Then on the device:

```sh
tetherrevctl on
tetherrevctl status
ifconfig en2 10.43.0.2 netmask 255.255.255.0 up
route add default 10.43.0.1
ping 10.43.0.1
```

The daemon does the `ifconfig`/route work itself when the toggle is on, but the manual commands are useful for diagnosing.

## Uninstall

```sh
dpkg -r com.tetherrev.tetherrev
```

The package restores DNS and the default route, stops the daemon, and removes its state directory.

## Optional host proxy

The proxy is deliberately off by default. It is only useful if you want:

- image downscaling for legacy Safari,
- content rewriting,
- ad/tracker blocking.

Those transformations need TLS termination and are not compatible with end-to-end QUIC/TLS. Normal TCP/UDP/QUIC does not use the proxy.

## FOSS

TetherRev is MIT licensed. No license server, no activation, no telemetry.
