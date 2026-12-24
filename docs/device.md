# TetherRev device notes

## Preferences

Domain: `net.tetherrev.tetherrev`

| Key | Type | Default |
|---|---|---|
| `Enabled` | boolean | false |
| `WAN` | boolean | true |
| `Interface` | string | auto |
| `Proxy` | boolean | false |
| `ImageConvert` | boolean | false |
| `CertHandling` | boolean | false |

## Daemon loop

`/usr/bin/tetherrevd` polls the domain every 2 seconds. When `Enabled` is true
it finds an `en*` interface, assigns `10.43.0.2/24`, and:

- `WAN=1` and host reachable: install a default route to `10.43.0.1`.
- `WAN=0`: remove the default route (LAN-only).
- DNS: write `nameserver 10.43.0.1` to `/etc/resolv.conf` and publish
  `State:/Network/Global/DNS` through `scutil` when available.

It backs up the previous default route and resolver into
`/var/mobile/Media/TetherRev/` and restores them on disable or uninstall.

## Manual control

```
tetherrevctl on
tetherrevctl wan-off
tetherrevctl iface en2
tetherrevctl status
```
