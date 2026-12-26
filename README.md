# TetherRev

TetherRev gives a jailbroken legacy iOS device (iOS 7 through 9, ARMv7) a native USB Ethernet LAN, Reverse WAN internet access through a Linux host, and an optional host HTTP proxy with ad blocking and image downscaling.

It uses Apple's native USB Ethernet link (`bridge100` on iOS and the Linux kernel `ipheth` driver) instead of `usbmuxd` tunnels. Direct TCP, UDP, and QUIC packets flow at layer 3 over the USB cable.

Tested on an iPad 2 (`iPad2,2`, iOS 9.3.5) and CachyOS (Arch Linux with NetworkManager).

## Features

- **USB LAN (`172.20.10.2` <-> `172.20.10.3`)**: Plug in the iPad, keep your Linux USB Ethernet profile on default **Automatic (DHCP)**, and both peers get on-link IPv4 addresses without running any daemon on the PC. The iPad's lease omits gateway and DNS options so your PC keeps its normal internet route.
- **Reverse WAN over default NetworkManager**: Switch the Linux USB Ethernet profile to NetworkManager's default **Shared to other computers** (`10.42.0.0/24` or any `10.42.x.0/24` subnet) and enable **Reverse WAN** on the iPad. No custom NetworkManager IP configuration is required.
- **Standalone hotspot activation**: `TetherRev.dylib` injects CoreTelephony entitlement and PDP hooks into `misd` while enabled and requests `MISManager` authentication automatically so `bridge100` and USB carrier (`en1`) come up without carrier provisioning.
- **Blue status bar toggle**: Keep or hide the blue Personal Hotspot status bar from **Settings -> TetherRev**.
- **Optional host HTTP proxy (`--proxy-only`)**: Run the Go helper on Linux without `sudo` alongside NetworkManager Reverse WAN to add host-based ad blocking, plain-HTTP image resizing, and live request telemetry. Toggling **Use host proxy** on the iPad probes `<gateway>:8080` and publishes `State:/Network/Global/Proxies` automatically while the proxy is reachable, then restores prior proxy settings if the proxy stops.

## How it works

```text
iPad (iOS 7-9, ARMv7)                               Linux host (ipheth)
=====================                               ===================
Settings -> TetherRev (TetherRevUI.bundle)
  | writes net.tetherrev.tetherrev + notify_post
  v
TetherRev.dylib
  |- SpringBoard / Preferences: Netrb (0x3ff/0x3fe), MISManager auth, blue-bar toggle
  |- misd: CoreTelephony entitlement & PDP hooks (active only when Enabled=true)
  v
bridge100 + en1 (USB NCM) <===== USB cable =====> enp2s0f0u* (ipheth, LOWER_UP)
  ^
tetherrevd (LaunchDaemon, POSIX sh)
  |- LAN mode (WAN=0): adds 172.20.10.2/24, runs tetherrevdhcp (BPF) -> leases 172.20.10.3/24
  |- WAN mode (WAN=1): stops DHCP server, runs `ipconfig set bridge100 DHCP`,
  |                    applies leased gateway (10.42.x.1) and State:/Network/Global/DNS
  |- Proxy (Proxy=1):  probes <host>:8080, publishes State:/Network/Global/Proxies,
                       and restores automatically if the proxy goes down
```

### Why BPF for iPad DHCP

When Personal Hotspot activates on iOS 9, `misd` starts Apple's `/usr/libexec/bootpd`, which holds UDP port 67 (`*.67`). `tetherrevdhcp` attaches directly to `/dev/bpf*` on `bridge100` with a classic BPF filter (`IPv4 + UDP + unfragmented + 68 -> 67`) and writes RFC 2131 Ethernet/IPv4/UDP replies directly onto `bridge100`. This avoids `EADDRINUSE` conflicts with `bootpd`, avoids Darwin's limited-broadcast interface rewrite, and delivers unicast replies before ARP exists.

## Requirements

- **iPad / iPhone**: Jailbroken iOS 7.0 through 9.x (ARMv7), `preferenceloader`, `mobilesubstrate`, and `network-cmds`.
- **Linux host**: `usbmuxd`, `libimobiledevice` (for pairing), the kernel `ipheth` driver (built into standard Linux kernels), and NetworkManager (or `go` 1.22+ for the optional host helper).

Pair the device once from Linux and accept the **Trust** prompt on the iPad:

```sh
sudo systemctl start usbmuxd.service
idevicepair pair
idevicepair validate
```

## Quick start

Install the ARMv7 `.deb` from `packages/` onto the iPad (for example with `dpkg -i` or Cydia) and let SpringBoard respring. Open **Settings -> TetherRev**.

### 1. Local USB LAN (no PC helper needed)

1. Connect the unlocked iPad over USB.
2. On Linux, leave the iPad's USB Ethernet profile on **Automatic (DHCP)**.
3. On the iPad, leave **Reverse WAN** off and turn **Enable TetherRev** on.
4. Wait a few seconds for `bridge100` to receive `172.20.10.2/24` and Linux to receive `172.20.10.3/24`.

Verify from Linux (replace `USB_IF` with your interface name from `ip -brief link`):

```sh
USB_IF=enp2s0f0u3c4i2
ip -4 address show dev "$USB_IF"
ping -I "$USB_IF" -c 3 172.20.10.2
```

### 2. Reverse WAN with default NetworkManager

1. On Linux, change the iPad USB Ethernet profile's IPv4 method to **Shared to other computers** using NetworkManager's default settings (no manual address needed).
2. On the iPad, turn **Reverse WAN** on and keep **Enable TetherRev** on.
3. Disconnect iPad Wi-Fi and test Safari or another app. `tetherrevd` runs `ipconfig set bridge100 DHCP`, installs the leased `10.42.x.1` gateway as the default route, and updates `State:/Network/Global/DNS`.
4. To return to LAN-only mode, turn **Reverse WAN** off on the iPad and switch Linux back to **Automatic (DHCP)**.

### 3. Optional host HTTP proxy on Reverse WAN

Build the Go host helper once on Linux:

```sh
go build -o build/tetherrev ./cmd/tetherrev
```

While NetworkManager's **Shared to other computers** Reverse WAN is active, start the proxy without `sudo`:

```sh
./build/tetherrev --proxy-only --adblock --max-image 1024 --rewrite
```

On the iPad, turn **Use host proxy** on in **Settings -> TetherRev** (or run `tetherrevctl proxy-on`). Within two seconds, `tetherrevd` verifies that `<gateway>:8080` accepts TCP connections, publishes `State:/Network/Global/Proxies`, and notifies `configd`. Live proxy requests print to your Linux terminal and JSON counters are available at `http://10.42.0.1:8081/`.

If you stop `./build/tetherrev`, `tetherrevd` detects that port 8080 is closed and restores `State:/Network/Global/Proxies` automatically so direct internet traffic keeps working.

For standalone Reverse WAN without NetworkManager Shared (running TetherRev's own DHCP, DNS, and iptables NAT), see [docs/host.md](docs/host.md).

## Settings and CLI reference

| Setting (**Settings -> TetherRev**) | `tetherrevctl` command | Default | Effect |
| --- | --- | --- | --- |
| **Enable TetherRev** | `tetherrevctl on` / `off` | Off | Enables hotspot, `bridge100` lifecycle, and `misd` hooks |
| **Show Blue Bar** | *(Settings only)* | On | Keeps or hides the blue tethering status bar |
| **Reverse WAN (internet via PC)** | `tetherrevctl wan-on` / `wan-off` | Off | Switches `bridge100` from LAN DHCP server to WAN DHCP client |
| **Use host proxy** | `tetherrevctl proxy-on` / `proxy-off` | Off | Publishes `<host>:8080` in `State:/Network/Global/Proxies` while reachable |
| **USB interface** | `tetherrevctl iface <name>` | `auto` | Selects `bridge100` automatically or pins an interface (`bridge*` / `en[1-9]*`) |

Run `tetherrevctl status` in an iPad shell to print current preferences, interfaces, default route, and `State:/Network/Global/Proxies`.

## Building from source

### ARMv7 `.deb` package (Linux + Theos)

Requires Theos at `~/theos` with the Linux iOS toolchain (`clang`, `ld64`, `ldid`) and `iPhoneOS11.4.sdk` targeting ARMv7 / iOS 7.0. See [docs/linux-theos-toolchain.md](docs/linux-theos-toolchain.md).

```sh
THEOS=$HOME/theos ./scripts/release_local.sh
```

`release_local.sh` runs `make package`, writes the signed ARMv7 `.deb` to `packages/`, and verifies architecture, Mach-O signatures, PreferenceBundle metadata, and maintainer scripts with `scripts/verify_deb.sh`.

### Host helper and tests

```sh
go build -o build/tetherrev ./cmd/tetherrev
go test -race ./...
cc -Wall -Wextra -Werror -O2 device/tests/TetherRevDHCPTest.c -o /tmp/tetherrev_dhcp_test && /tmp/tetherrev_dhcp_test && rm -f /tmp/tetherrev_dhcp_test
python3 device/tests/daemon_smoke.py
```

## Repository layout

| Path | Role |
| --- | --- |
| `device/src/TetherRevTweak.xm`, `TetherRevTweak.m` | MobileSubstrate tweak (`SpringBoard`, `Preferences`, `misd`) |
| `device/src/TetherRevUI.m` | PreferenceLoader bundle (`TetherRevUI.bundle`) |
| `device/src/TetherRevDHCP.c` | ARMv7 BPF/UDP DHCP responder, preference reader, Darwin notify, and TCP probe tool |
| `package/data/usr/bin/tetherrevd` | Root LaunchDaemon managing LAN, Reverse WAN, and system proxy state |
| `package/data/usr/bin/tetherrevctl` | iPad CLI control and status script |
| `cmd/tetherrev/main.go` | Optional Linux host helper (`--proxy-only`, `--wan`, `--no-wan`, `--status`, `--cleanup`) |
| `internal/proxy`, `internal/adblock`, `internal/dhcpsrv`, `internal/dnssrv`, `internal/hostnet` | Host proxy, image downscaler, adblock, DHCP, DNS, and NAT packages |
| `device/tests/` | C DHCP/BPF unit tests and Python daemon lifecycle smoke test |

## Current limitations

- **HTTPS proxy mode is passthrough**: `--adblock` blocks curated tracker domains on both HTTP and HTTPS `CONNECT`, while `--max-image` downscaling applies to plain HTTP responses only. TLS MITM and CA trust management are not enabled in this proxy.
- **IPv4 provisioning**: TetherRev manages IPv4 LAN, Reverse WAN routing, and DNS. IPv6 link-local addresses work natively on the interface, while IPv6 routing and advertisements are not configured.
- **Target coverage**: Verified on an iPad 2 (`iPad2,2`, iOS 9.3.5) and CachyOS. Other iOS 7 to 9 ARMv7 devices share the same Netrb, `misd`, and `configd` interfaces, although carrier-specific quirks may differ.

## Documentation

- [Use-case setup guide](docs/use-cases.md)
- [Linux host helper and proxy reference](docs/host.md)
- [Device services and daemon details](docs/device.md)
- [Linux Theos build guide](docs/linux-theos-toolchain.md)
- [Current verification status](docs/status.md)
- [Networking roadmap](docs/networking-plan.md)

## License

MIT. See [LICENSE](LICENSE).
