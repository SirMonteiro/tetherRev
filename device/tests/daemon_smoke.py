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
    commands = {
        'ifconfig': '''case "$*" in
bridge100) cat "$TESTROOT/bridge"; test ! -f "$TESTROOT/alias" || echo 'inet 10.43.0.2 netmask 0xffffff00 broadcast 10.43.0.255';;
'bridge100 inet 10.43.0.2 netmask 255.255.255.0 alias') touch "$TESTROOT/alias"; echo alias-add >>"$TESTROOT/events";;
'bridge100 inet 10.43.0.2 -alias') rm -f "$TESTROOT/alias"; echo alias-remove >>"$TESTROOT/events";;
*) exit 1;;
esac''',
        'dhcp': '''if [ "$1" = --preferences ]; then cat "$TESTROOT/prefs"; exit; fi
echo "dhcp-start $1" >>"$TESTROOT/events"
trap 'echo dhcp-stop >>"$TESTROOT/events"; exit 0' TERM
while :; do /usr/bin/sleep 0.03; done''',
        'logger': 'exit 0',
        'sleep': 'exec /usr/bin/sleep 0.04',
        'route': 'echo unexpected-route-call >>"$TESTROOT/events"; exit 1',
        'scutil': 'echo unexpected-scutil-call >>"$TESTROOT/events"; exit 1',
    }
    for name, script in commands.items():
        path = binary / name
        path.write_text('#!/bin/sh\n' + script + '\n')
        path.chmod(0o755)
    daemon = root / 'daemon'
    daemon.write_text(source.replace('STATE_DIR=/var/run/tetherrev', f'STATE_DIR={root}/state')
                            .replace('DHCP=/usr/bin/tetherrevdhcp', f'DHCP={binary}/dhcp'))
    env = dict(os.environ, TESTROOT=tmp, PATH=f'{binary}:' + os.environ['PATH'])
    (root/'prefs').write_text('1 0 auto\n')
    (root/'bridge').write_text('bridge100: flags=1<UP>\n  member: en2 flags=3\n')
    events = root / 'events'
    def await_event(event, count=1):
        deadline = time.monotonic() + 5
        while time.monotonic() < deadline:
            if events.is_file() and events.read_text().splitlines().count(event) >= count:
                return
            time.sleep(0.03)
        raise AssertionError((event, events.read_text() if events.is_file() else 'no events'))
    with subprocess.Popen(['sh', str(daemon)], env=env, stdout=subprocess.DEVNULL) as proc:
        try:
            await_event('dhcp-start bridge100')
            time.sleep(0.15)
            assert events.read_text().splitlines().count('dhcp-start bridge100') == 1
            (root/'prefs').write_text('0 0 auto\n')
            await_event('alias-remove')
            await_event('dhcp-stop')
            (root/'bridge').write_text('bridge100: flags=1<UP>\n  member: en2 flags=3\n  member: ap0 flags=3\n')
            (root/'prefs').write_text('1 0 auto\n')
            time.sleep(0.3)
            assert events.read_text().splitlines().count('dhcp-start bridge100') == 1
            (root/'bridge').write_text('bridge100: flags=1<UP>\n  member: en2 flags=3\n')
            await_event('dhcp-start bridge100', 2)
            assert 'unexpected-' not in events.read_text()
            print('PASS enable starts DHCP once, off removes owned alias, mixed bridge waits, clean re-enable works, LAN leaves routing and DNS alone')
        finally:
            proc.terminate()
            proc.wait(timeout=5)
