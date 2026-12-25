from pathlib import Path
import os
import subprocess
import tempfile
import time

source = (Path(__file__).resolve().parents[2] / 'package/data/usr/bin/tetherrevd').read_text()
with tempfile.TemporaryDirectory(prefix='tetherrev-daemon-fixture-') as tmp:
    root = Path(tmp)
    binary = root / 'bin'
    binary.mkdir()
    (root / 'gateway').write_text('192.168.1.1\n')
    (root / 'dns_global').write_text('<dictionary> {\n  ServerAddresses : <array> {\n    0 : 192.168.1.1\n  }\n}\n')
    (root / 'wan_router').write_text('')
    (root / 'wan_dns').write_text('')

    commands = {
        'ifconfig': '''case "$*" in
bridge100)
    cat "$TESTROOT/bridge"
    test ! -f "$TESTROOT/alias" || echo '        inet 172.20.10.2 netmask 0xffffff00 broadcast 172.20.10.255'
    ;;
'bridge100 inet 172.20.10.2 netmask 255.255.255.0 alias')
    touch "$TESTROOT/alias"
    echo alias-add >>"$TESTROOT/events"
    ;;
'bridge100 inet 172.20.10.2 -alias')
    rm -f "$TESTROOT/alias"
    echo alias-remove >>"$TESTROOT/events"
    ;;
*) exit 1;;
esac''',
        'dhcp': '''if [ "$1" = --preferences ]; then cat "$TESTROOT/prefs"; exit; fi
echo "dhcp-start $1" >>"$TESTROOT/events"
trap 'echo dhcp-stop >>"$TESTROOT/events"; exit 0' TERM
while :; do /usr/bin/sleep 0.03; done''',
        'ipconfig': '''case "$1:$2:$3" in
set:bridge100:DHCP)
    echo "ipconfig-dhcp" >>"$TESTROOT/events"
    ;;
set:bridge100:NONE)
    echo "ipconfig-none" >>"$TESTROOT/events"
    : >"$TESTROOT/wan_router"
    : >"$TESTROOT/wan_dns"
    ;;
getoption:bridge100:router)
    cat "$TESTROOT/wan_router"
    ;;
getoption:bridge100:domain_name_server)
    cat "$TESTROOT/wan_dns"
    ;;
getpacket:bridge100:)
    exit 0
    ;;
*) exit 1;;
esac''',
        'route': '''case "$1:$2:$3" in
-n:get:default)
    gw=$(cat "$TESTROOT/gateway" 2>/dev/null || true)
    [ -n "$gw" ] || exit 1
    printf '    gateway: %s\n' "$gw"
    ;;
change:default:*)
    printf '%s\n' "$3" >"$TESTROOT/gateway"
    echo "route-change $3" >>"$TESTROOT/events"
    ;;
add:default:*)
    printf '%s\n' "$3" >"$TESTROOT/gateway"
    echo "route-add $3" >>"$TESTROOT/events"
    ;;
delete:default:*)
    : >"$TESTROOT/gateway"
    echo "route-delete $3" >>"$TESTROOT/events"
    ;;
*) exit 1;;
esac''',
        'scutil': r'''cmd=$(cat)
case "$cmd" in
'show State:/Network/Global/DNS')
    cat "$TESTROOT/dns_global" 2>/dev/null || true
    ;;
'show State:/Network/Service/com.tetherrev.USB/PreviousDNS')
    cat "$TESTROOT/dns_backup" 2>/dev/null || true
    ;;
*'get State:/Network/Global/DNS'*'set State:/Network/Service/com.tetherrev.USB/PreviousDNS'*)
    cp "$TESTROOT/dns_global" "$TESTROOT/dns_backup"
    ;;
*'get State:/Network/Service/com.tetherrev.USB/PreviousDNS'*'set State:/Network/Global/DNS'*)
    cp "$TESTROOT/dns_backup" "$TESTROOT/dns_global"
    echo "dns-restore" >>"$TESTROOT/events"
    ;;
*'d.add ServerAddresses * '*)
    servers=$(printf '%s\n' "$cmd" | sed -n 's/^d\.add ServerAddresses \* //p')
    printf '<dictionary> {\n  ServerAddresses : <array> {\n    0 : %s\n  }\n}\n' "$servers" >"$TESTROOT/dns_global"
    echo "dns-set $servers" >>"$TESTROOT/events"
    ;;
*'remove State:/Network/Global/DNS'*)
    rm -f "$TESTROOT/dns_global"
    echo "dns-remove" >>"$TESTROOT/events"
    ;;
*'remove State:/Network/Service/com.tetherrev.USB/PreviousDNS'*)
    rm -f "$TESTROOT/dns_backup"
    ;;
esac''',
        'awk': 'echo "unexpected-awk-call" >>"$TESTROOT/events"; exit 127',
        'gawk': 'echo "unexpected-gawk-call" >>"$TESTROOT/events"; exit 127',
        'logger': 'exit 0',
        'sleep': 'exec /usr/bin/sleep 0.04',
    }
    for name, script in commands.items():
        path = binary / name
        path.write_text('#!/bin/sh\n' + script + '\n')
        path.chmod(0o755)

    daemon = root / 'daemon'
    daemon.write_text(source.replace('STATE_DIR=/var/run/tetherrev', f'STATE_DIR={root}/state')
                            .replace('DHCP=/usr/bin/tetherrevdhcp', f'DHCP={binary}/dhcp'))
    env = dict(os.environ, TESTROOT=tmp, PATH=f'{binary}:' + os.environ['PATH'])
    events = root / 'events'

    def await_event(event, count=1):
        deadline = time.monotonic() + 5
        while time.monotonic() < deadline:
            if events.is_file() and events.read_text().splitlines().count(event) >= count:
                return
            time.sleep(0.03)
        raise AssertionError((event, events.read_text() if events.is_file() else 'no events'))

    # 1. Real iOS 9.3.5 ifconfig bridge100 output has NO member: lines.
    (root / 'prefs').write_text('1 0 auto\n')
    (root / 'bridge').write_text(
        'bridge100: flags=8863<UP,BROADCAST,SMART,RUNNING,SIMPLEX,MULTICAST> mtu 1500\n'
        '        ether 06:54:53:a1:28:64\n'
    )
    with subprocess.Popen(['sh', str(daemon)], env=env, stdout=subprocess.DEVNULL) as proc:
        try:
            await_event('alias-add')
            await_event('dhcp-start bridge100')
            time.sleep(0.15)
            assert events.read_text().splitlines().count('dhcp-start bridge100') == 1
            assert 'route-' not in events.read_text()
            assert 'dns-' not in events.read_text()

            # 2. Switch to Reverse WAN: stops iPad DHCP server, drops LAN alias, acquires NM 10.42.0.1 lease.
            (root / 'prefs').write_text('1 1 auto\n')
            await_event('dhcp-stop')
            await_event('alias-remove')
            await_event('ipconfig-dhcp')
            (root / 'wan_router').write_text('10.42.0.1\n')
            (root / 'wan_dns').write_text('10.42.0.1\n')
            await_event('route-change 10.42.0.1')
            await_event('dns-set 10.42.0.1')

            # 3. NetworkManager allocates a different shared subnet (10.42.1.1): updates route/DNS without losing original 192.168.1.1.
            (root / 'wan_router').write_text('10.42.1.1\n')
            (root / 'wan_dns').write_text('10.42.1.1\n')
            await_event('route-change 10.42.1.1')
            await_event('dns-set 10.42.1.1')

            # 4. Return to LAN mode: restores original 192.168.1.1 gateway & DNS, releases DHCP client, restarts iPad DHCP server.
            (root / 'prefs').write_text('1 0 auto\n')
            await_event('route-change 192.168.1.1')
            await_event('dns-restore')
            await_event('ipconfig-none')
            await_event('alias-add', 2)
            await_event('dhcp-start bridge100', 2)

            # 5. Disable TetherRev, then test mixed bridge rejection when member: lines ARE reported.
            (root / 'prefs').write_text('0 0 auto\n')
            await_event('dhcp-stop', 2)
            await_event('alias-remove', 2)
            (root / 'bridge').write_text(
                'bridge100: flags=8863<UP,BROADCAST,SMART,RUNNING,SIMPLEX,MULTICAST> mtu 1500\n'
                '        member: en1 flags=3\n'
                '        member: ap1 flags=3\n'
            )
            (root / 'prefs').write_text('1 0 auto\n')
            time.sleep(0.25)
            assert events.read_text().splitlines().count('dhcp-start bridge100') == 2

            # 6. Clean single wired member resumes cleanly.
            (root / 'bridge').write_text(
                'bridge100: flags=8863<UP,BROADCAST,SMART,RUNNING,SIMPLEX,MULTICAST> mtu 1500\n'
                '        member: en1 flags=3\n'
            )
            await_event('dhcp-start bridge100', 3)
            assert 'unexpected-' not in events.read_text()
            print('PASS iOS9 memberless bridge100 LAN (no awk), WAN DHCP 10.42.0.1->10.42.1.1 transition, restore to 192.168.1.1, and mixed-member guard')
        finally:
            proc.terminate()
            proc.wait(timeout=5)
