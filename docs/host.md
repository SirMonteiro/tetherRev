# Host behavior

`tetherrev` does five things:

1. Finds the USB NCM interface automatically from sysfs (`ipheth`, `cdc_ncm`,
   `cdc_ether`, `rndis_host`, `usbnet`) or uses `--iface`.
2. Adds `10.43.0.1/24` and brings the link up.
3. Starts a fixed-lease DHCP server for `10.43.0.2` and a DNS forwarder on
   `10.43.0.1:53`.
4. When WAN is enabled, turns on `net.ipv4.ip_forward` and appends
   `MASQUERADE` and `FORWARD` rules only for `10.43.0.0/24`.
5. On SIGINT/SIGTERM it removes the rules, restores the previous
   `ip_forward` value, and deletes the address.

State is written to `/tmp/tetherrev-state.json` so `tetherrev --cleanup` can
recover after a crash.

## LAN-only mode

`--no-wan` skips the NAT rules. The device can still reach every host service
at `10.43.0.1` (SSH, HTTP, SMB, game servers) and host services can reach the
device at `10.43.0.2`.

## Ports

| Port | Use |
|---|---|
| 67/udp | DHCP |
| 53/udp | DNS forwarder |
| 8080/tcp | optional host proxy |
| 8081/tcp | status JSON |

The proxy is only started with `--proxy`, `--rewrite`, or `--adblock`.
