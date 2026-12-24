#!/usr/bin/env python3
"""Generate a PreferenceLoader bundle plist for TetherRev.

Kept for reference; the package uses a bundled TetherRevUI.dylib in
/Library/MobileSubstrate/DynamicLibraries and a thin PreferenceLoader entry.
"""
import plistlib, sys
from pathlib import Path

out = Path(sys.argv[1] if len(sys.argv) > 1 else 'TetherRev.bundle')
out.mkdir(parents=True, exist_ok=True)
plist = {
    'CFBundleIdentifier': 'com.tetherrev.tetherrevui',
    'CFBundleExecutable': 'TetherRevUI',
    'CFBundleName': 'TetherRevUI',
    'CFBundlePackageType': 'BNDL',
    'CFBundleShortVersionString': '1.0.1',
    'CFBundleVersion': '1.0.1',
    'NSPrincipalClass': 'TetherRevController',
}
(out / 'Info.plist').write_bytes(plistlib.dumps(plist))
print('wrote', out / 'Info.plist')
