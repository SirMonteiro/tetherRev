# CachyOS host helper

The Go host helper (`tetherRev/build/tetherrev`) is optional. Basic USB LAN
(`172.20.10.2` / `172.20.10.3`) and default NetworkManager Shared Reverse WAN
(`10.42.0.0/24`) work without running it.

Build it once on CachyOS:

```sh
cd tetherRev
go build -o build/tetherrev ./cmd/tetherrev
```

## Mode 1: Proxy only on top of NetworkManager Reverse WAN (recommended)

When NetworkManager's **Shared to other computers** is active, NetworkManager
already owns the USB interface IP (`10.42.0.1` or `10.42.x.1`), DHCP on port
67, DNS on port 53, and NAT. Use `--proxy-only` so `tetherrev` does not touch
any of those and does not need `sudo`:

```sh
./build/tetherrev --proxy-only
```

With optional features enabled:

```sh
./build/tetherrev --proxy-only --adblock --max-image 1024 --rewrite
```

`--proxy-only` auto-detects the Apple USB Ethernet interface (`enp2s0f0u3c4i2`)
and binds to its current IPv4 address (for example `10.42.0.1:8080` and status
`10.42.0.1:8081`). Pass `--iface IFACE` if multiple USB interfaces exist, or
`--listen 10.42.0.1:8080` to pick an explicit address and port.

| Flag | Behavior |
| --- | --- |
| `--proxy-only` | Starts only the HTTP proxy (`:8080`) and status JSON (`:8081`) on the USB interface's existing IPv4 address. Leaves NetworkManager DHCP, DNS, IP, and NAT untouched. No `sudo` required. |
| `--adblock` | Blocks curated ad/tracker hosts (returns `204 No Content` for HTTP and `403 Forbidden` for HTTPS `CONNECT`). |
| `--max-image PX` | Downscales oversized plain-HTTP PNG/JPEG/GIF images to fit within `PX` pixels and re-encodes them as JPEG (for example `1024`). |
| `--rewrite` | Enables the plain-HTTP response inspection pipeline alongside `--max-image`. |
| `--listen IP:PORT` | Overrides the proxy bind address and port (default `<usb-ip>:8080`). |

### Current proxy limits on iOS 9

- Plain HTTP traffic passing through `http://<usb-ip>:8080` gets `--adblock`
  and `--max-image` resizing.
- HTTPS `CONNECT` tunnels pass TLS end-to-end (with `--adblock` host blocking
  before connecting). TLS MITM / CA trust injection for legacy HTTPS
  compatibility is not enabled in this proxy yet; direct TCP, UDP, and QUIC
  bypass the proxy and flow over normal IPv4 Reverse WAN routing.
- The **Use host proxy** switch in **Settings -> TetherRev** (or `tetherrevctl proxy-on`)
  probes `<gateway>:8080` in Reverse WAN mode (or `172.20.10.3:8080` in LAN mode)
  and publishes `State:/Network/Global/Proxies` automatically while port 8080 is
  reachable. If you stop `./build/tetherrev`, `tetherrevd` restores the previous
  `State:/Network/Global/Proxies` state automatically. Live proxy activity prints
  to stdout and JSON counters are available at `http://10.42.0.1:8081/`.

## Mode 2: Standalone Reverse WAN helper (without NetworkManager Shared)

Use `--wan` only when NetworkManager's **Shared to other computers** is OFF on
the USB interface (otherwise NetworkManager's `dnsmasq` already holds UDP port
67 and DNS port 53).

```sh
sudo ./build/tetherrev --iface enp2s0f0u3c4i2 --wan --proxy --adblock --max-image 1024
```

| Listener | Purpose |
| --- | --- |
| `10.42.0.1:67` UDP | DHCP server leasing `10.42.0.2/24` (router and DNS `10.42.0.1`) to the iPad |
| `10.42.0.1:53` TCP and UDP | WAN DNS forwarder using `/etc/resolv.conf` |
| `10.42.0.1:8080` TCP | Optional explicit HTTP proxy (when `--proxy` or transform flags are set) |
| `10.42.0.1:8081` TCP | JSON status |

Press Ctrl-C to stop the helper and restore NAT rules and any address it added.
Use `sudo ./build/tetherrev --status` to inspect `/run/tetherrev/host.json` and
`sudo ./build/tetherrev --cleanup` after an unexpected exit.
