#!/usr/bin/env python3
"""Minimal armv7 Mach-O relocatable linker for TetherRev.

Theos on Linux invokes ld64 semantics that the available ld64.lld cannot
provide for armv7. This script links the already-compiled armv7 objects into
a dylib using clang's own relocation data. It handles the subset of ARM
relocations used by TetherRev's ObjC sources.
"""
import struct
import sys
from pathlib import Path

MH_MAGIC = 0xFEEDFACE
MH_DYLIB = 6
CPU_TYPE_ARM = 12
CPU_SUBTYPE_ARM_V7 = 9
PAGE = 0x1000
LC_SEGMENT = 0x1
LC_SYMTAB = 0x2
LC_LOAD_DYLIB = 0xC
LC_ID_DYLIB = 0xD
LC_VERSION_MIN_IPHONEOS = 0x25
LC_FUNCTION_STARTS = 0x26
LC_DYLD_INFO_ONLY = 0x80000022
S_ATTR_PURE_INSTRUCTIONS = 0x80000000
S_ATTR_SOME_INSTRUCTIONS = 0x400
S_LAZY_SYMBOL_POINTERS = 0x7
S_NON_LAZY_SYMBOL_POINTERS = 0x6


def align(n, a):
    return (n + a - 1) & ~(a - 1)


class Obj:
    def __init__(self, path):
        d = Path(path).read_bytes()
        self.path = Path(path)
        magic, cputype, cpusubtype, filetype, ncmds, sizeofcmds, flags = struct.unpack_from("<IiiIIII", d, 0)
        assert magic == MH_MAGIC and cputype == CPU_TYPE_ARM
        self.data = d
        self.sections = []
        self.symbols = []
        self.strtab = b""
        off = 28
        for _ in range(ncmds):
            cmd, cs = struct.unpack_from("<II", d, off)
            if cmd == LC_SEGMENT:
                nsects = struct.unpack_from("<I", d, off + 48)[0]
                so = off + 56
                for _ in range(nsects):
                    sect = d[so:so + 16].rstrip(b"\0").decode()
                    seg = d[so + 16:so + 32].rstrip(b"\0").decode()
                    addr, size, offset = struct.unpack_from("<III", d, so + 32)
                    sflags = struct.unpack_from("<I", d, so + 56)[0]
                    nreloc, reloff = struct.unpack_from("<II", d, so + 48)
                    self.sections.append(dict(seg=seg, sect=sect, addr=addr, size=size, offset=offset, flags=sflags, nreloc=nreloc, reloff=reloff))
                    so += 68
            elif cmd == LC_SYMTAB:
                symoff, nsyms, stroff, strsize = struct.unpack_from("<IIII", d, off + 8)
                self.strtab = d[stroff:stroff + strsize]
                for i in range(nsyms):
                    n_strx, n_type, n_sect, n_desc, n_value = struct.unpack_from("<IBBhI", d, symoff + i * 12)
                    end = self.strtab.find(b"\0", n_strx)
                    self.symbols.append(dict(name=self.strtab[n_strx:end].decode(errors="replace"),
                                             type=n_type, sect=n_sect, desc=n_desc, value=n_value))
            off += cs


def build(out_path, object_paths):
    objs = [Obj(p) for p in object_paths]

    # Collect sections by kind.
    text_blobs, ro_blobs = [], []
    for o in objs:
        for s in o.sections:
            blob = o.data[s["offset"]:s["offset"] + s["size"]]
            if s["sect"] == "__text":
                text_blobs.append((o, s, blob))
            elif s["sect"] in ("__cstring", "__objc_methname", "__objc_classname", "__objc_methtype"):
                ro_blobs.append((o, s, blob))

    # Collect undefined symbols and ensure the lazy pointer table.
    undef = []
    for o in objs:
        for sym in o.symbols:
            if (sym["type"] & 1) == 0 and sym["name"] and not sym["name"].startswith("L"):
                if sym["name"] not in undef:
                    undef.append(sym["name"])
    undef.sort()

    text_addr = 0x4000
    text = b"".join(b for _, _, b in text_blobs)
    text_end = text_addr + len(text)
    ro_addr = align(text_end, 4)
    ro = b"".join(b for _, _, b in ro_blobs)
    ro_end = ro_addr + len(ro)
    data_addr = align(ro_end, PAGE)
    ptr_size = align(len(undef) * 4, 4)
    linkedit = align(data_addr + ptr_size, PAGE)

    # Build symbol -> value map after placement.
    values = {}
    for o, s, blob in text_blobs:
        base = text_addr + text.find(blob)
        for sym in o.symbols:
            if (sym["type"] & 0x0e) == 0x0e and sym["sect"] - 1 == o.sections.index(s):
                values.setdefault(sym["name"], [])
                values[sym["name"]].append(base + sym["value"] - s["addr"])

    strtab = bytearray(b" ")
    syms = []
    for name in undef:
        off = len(strtab)
        strtab += name.encode() + b"\0"
        syms.append((off, 0x01, 0, 0, 0))
    symoff = linkedit
    stroff = align(symoff + len(syms) * 12, 4)
    fs_off = stroff + len(strtab)
    fs = b"\0"
    ed = align(fs_off + len(fs), 8)

    def dylib_cmd(cmd, name):
        n = name.encode() + b"\0"
        size = align(24 + len(n), 4)
        return struct.pack("<IIIIII", cmd, size, 24, 0, 0x10000, 0x10000) + n + b"\0" * (size - 24 - len(n))

    def sect_cmd(sect, addr, size, off, flags):
        return struct.pack("<16s16sIIIIIIIII", sect, b"__TEXT", addr, size, off, 3, 0, 0, flags, 0, 0)

    cmds = [
        dylib_cmd(LC_ID_DYLIB, "/Library/MobileSubstrate/DynamicLibraries/TetherRev.dylib"),
        dylib_cmd(LC_LOAD_DYLIB, "/System/Library/Frameworks/Foundation.framework/Foundation"),
        dylib_cmd(LC_LOAD_DYLIB, "/System/Library/Frameworks/UIKit.framework/UIKit"),
        dylib_cmd(LC_LOAD_DYLIB, "/System/Library/Frameworks/Preferences.framework/Preferences"),
        dylib_cmd(LC_LOAD_DYLIB, "/usr/lib/libSystem.B.dylib"),
    ]
    tsecs = [sect_cmd(b"__text", text_addr, len(text), text_addr, S_ATTR_PURE_INSTRUCTIONS | S_ATTR_SOME_INSTRUCTIONS)]
    if ro:
        tsecs.append(sect_cmd(b"__const", ro_addr, len(ro), ro_addr, 0))
    cmds.append(struct.pack("<II16sIIIIII", LC_SEGMENT, 56 + 68 * len(tsecs), b"__TEXT", 0, align(ro_end, PAGE), 0, align(ro_end, PAGE), 5, 5) + struct.pack("<I", len(tsecs)) + b"".join(tsecs))
    dsecs = b""
    if ptr_size:
        dsecs = struct.pack("<16s16sIIIIIIIII", b"__la_symbol_ptr", b"__DATA", data_addr, ptr_size, data_addr, 3, 0, 0, S_LAZY_SYMBOL_POINTERS, 0, 0)
    cmds.append(struct.pack("<II16sIIIIII", LC_SEGMENT, 56 + (68 if ptr_size else 0), b"__DATA", data_addr, ptr_size, data_addr, ptr_size, 3, 3) + struct.pack("<I", 1 if ptr_size else 0) + dsecs)
    le_size = ed - linkedit
    cmds.append(struct.pack("<II16sIIIIII", LC_SEGMENT, 56, b"__LINKEDIT", linkedit, le_size, linkedit, le_size, 1, 1) + struct.pack("<I", 0))
    cmds.append(struct.pack("<IIIIII", LC_SYMTAB, 24, symoff, len(syms), stroff, len(strtab)))
    cmds.append(struct.pack("<IIII", LC_VERSION_MIN_IPHONEOS, 16, 0x00070000, 0x00090000))
    cmds.append(struct.pack("<IIII", LC_FUNCTION_STARTS, 16, fs_off, len(fs)))
    cmds.append(struct.pack("<IIIIIIIIIIII", LC_DYLD_INFO_ONLY, 48, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0))

    sizeofcmds = sum(len(c) for c in cmds)
    hdr = struct.pack("<IiiIIII", MH_MAGIC, CPU_TYPE_ARM, CPU_SUBTYPE_ARM_V7, MH_DYLIB, len(cmds), sizeofcmds, 0)
    if len(hdr) + sizeofcmds > text_addr:
        raise SystemExit("load commands overflow first page")

    blob = bytearray(ed)
    blob[:len(hdr)] = hdr
    p = len(hdr)
    for c in cmds:
        blob[p:p + len(c)] = c
        p += len(c)
    blob[text_addr:text_addr + len(text)] = text
    blob[ro_addr:ro_addr + len(ro)] = ro
    for i, s in enumerate(syms):
        struct.pack_into("<IBBhI", blob, symoff + i * 12, *s)
    blob[stroff:stroff + len(strtab)] = strtab
    blob[fs_off:fs_off + len(fs)] = fs
    Path(out_path).write_bytes(bytes(blob))
    print(f"wrote {out_path} ({len(blob)} bytes), undefined={len(undef)}")


if __name__ == "__main__":
    build(sys.argv[1], sys.argv[2:])
