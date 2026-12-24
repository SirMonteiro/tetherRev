# TetherRev

**TetherRev** is a free, open-source Cydia/PreferenceLoader package for legacy jailbroken iOS devices. It turns the USB CDC-NCM link into a normal IPv4 LAN, clears the `NO-CARRIER` state through the same Netrb path TetherMe uses, and can optionally reverse-tether internet from your computer.

## Settings

The primary controls live in **Settings → TetherRev**:

- **Enable TetherRev** — starts the daemon and enables the native hotspot
- **Reverse WAN (internet via PC)** — default on; turn off for LAN-only
- **USB interface** — `auto`, or a fixed `en*` name
- **Use host proxy** — optional, off by default
- **Image conversion** / **Certificate handling** — optional host-proxy features

No PC or iPad terminal is required for normal use. `tetherrevctl` is provided as an optional CLI.

## What it does

- `TetherRev.dylib` calls Netrb global service state (`0x3ff` on, `0x3fe` off) and MobileWiFi MIS discovery. That is the step that makes the host USB interface leave `NO-CARRIER`.
- `TetherRevUI.dylib` provides the editable Settings controller.
- `tetherrevd` assigns `10.43.0.2/24` to the iOS USB interface, sets DNS to `10.43.0.1`, and manages the default route.
- The host assigns `10.43.0.1/24`, serves DHCP/DNS, and optionally runs `iptables` NAT for `10.43.0.0/24`.

## Addresses

| Side | Address |
|---|---|
| Host USB | `10.43.0.1/24` |
| Device USB | `10.43.0.2/24` |
| DHCP lease | fixed `10.43.0.2` |
| DNS | `10.43.0.1` |

## Host

```sh
go build -o build/tetherrev ./cmd/tetherrev
sudo ./build/tetherrev            # WAN on
sudo ./build/tetherrev --no-wan   # LAN only
```

The host auto-detects `ipheth`, `cdc_ncm`, `cdc_ether`, `rndis_host`, or `usbnet`, or accepts `--iface`.

## Build

```sh
./scripts/package_deb.sh
```

Produces `dist/com.tetherrev.tetherrev_1.0.1_iphoneos-arm.deb`.

The device dylibs are optional. If `scripts/build_device.sh` cannot link them on your host, the shell/plist package still builds and `tetherrevhotspot` can perform the one-shot Netrb step.

## Uninstall

```sh
dpkg -r com.tetherrev.tetherrev
```

`prerm` restores the default route and DNS and stops `tetherrevd`.

## License

MIT. No license server, no activation, no telemetry.
