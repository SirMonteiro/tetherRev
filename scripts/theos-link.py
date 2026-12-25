#!/usr/bin/env python3
"""Theos linker shim for TetherRev."""
import subprocess
import sys
from pathlib import Path

args = sys.argv[1:]
out = None
objs = []
for i, a in enumerate(args):
    if a == "-o":
        out = args[i + 1]
    elif a.endswith(".o") and Path(a).exists():
        objs.append(a)

if not out or not objs:
    sys.stderr.write("theos-link: missing -o or object files\n")
    sys.exit(2)

script = Path(__file__).resolve().parent / "macho_link.py"
subprocess.check_call([sys.executable, str(script), out] + objs)
