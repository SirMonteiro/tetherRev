# TetherRev

TetherRev connects a jailbroken iPad to a Linux workstation over the Apple USB
Ethernet interface. Test3 adds an iPad-side DHCP server and a **Show Blue Bar**
switch. The iPad uses `10.43.0.2/24` and offers `10.43.0.1/24` to one PC.

- [Connect the local LAN or share the PC's Internet connection](docs/use-cases.md)
- [Build the ARMv7 package with Theos](docs/linux-theos-toolchain.md)
- [Check what passed and what still needs an iPad test](docs/status.md)
- [Read the reverse WAN and proxy feature plan](docs/networking-plan.md)

On the iPad, open **Settings → TetherRev**, leave **Reverse WAN** off, and
turn **Enable TetherRev** on. The PC can get its local address from DHCP
without the host helper. To share the PC's Internet connection, configure
NetworkManager shared mode or start the optional helper before switching on
**Reverse WAN**.

```sh
make package
```

Theos defaults to `~/theos`. The package is written to `packages/`.
The project uses the MIT license.
