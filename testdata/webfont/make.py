#!/usr/bin/env python3
"""Wraps the plain fonts in this directory as WOFF and WOFF2 files.

Needs fontTools and brotli (pip install fonttools brotli). The plain fonts
truetype.ttf, cff.otf, cff2.otf and collection.ttc come from
`WEBFONT_SOURCES=. go test -run TestWriteWebFontSources`; NotoSans-Subset-Regular.ttf
is listed in README.md. The wrapped files are what the tests unwrap and
compare with the plain fonts.

    python3 make.py
"""
import struct

import brotli
from fontTools.ttLib import TTFont


def wrap(src, dst, flavor, transform=True, hmtx=False):
    f = TTFont(src)
    f.flavor = flavor
    if flavor == "woff2":
        from fontTools.ttLib.woff2 import WOFF2FlavorData

        data = WOFF2FlavorData()
        if not transform:
            data.transformedTables = set()
        elif hmtx:
            data.transformedTables = {"glyf", "loca", "hmtx"}
        f.flavorData = data
    f.save(dst)


def base128(n):
    out = [n & 0x7F]
    n >>= 7
    while n:
        out.append(0x80 | (n & 0x7F))
        n >>= 7
    return bytes(reversed(out))


def u255(n):
    if n < 253:
        return bytes([n])
    if n < 506:
        return bytes([255, n - 253])
    if n < 762:
        return bytes([254, n - 506])
    return bytes([253]) + struct.pack(">H", n)


def woff2_collection(src, dst):
    """Writes a WOFF2 file of a collection with no table transforms.

    fontTools does not write collections, so the file is built here: one
    table directory shared by all fonts, tables stored as they are.
    """
    data = open(src, "rb").read()
    # Collect distinct tables by (offset, length) in the source file.
    entries = []  # (tag, offset, length)
    index = {}
    fonts = []
    nfonts = struct.unpack(">I", data[8:12])[0]
    for i in range(nfonts):
        off = struct.unpack(">I", data[12 + 4 * i : 16 + 4 * i])[0]
        flavor = data[off : off + 4]
        n = struct.unpack(">H", data[off + 4 : off + 6])[0]
        idx = []
        for k in range(n):
            e = off + 12 + 16 * k
            tag = data[e : e + 4]
            toff, tlen = struct.unpack(">II", data[e + 8 : e + 16])
            key = (tag, toff, tlen)
            if key not in index:
                index[key] = len(entries)
                entries.append(key)
            idx.append((tag, index[key]))
        fonts.append((flavor, idx))
    directory = b""
    stream = b""
    for tag, toff, tlen in entries:
        # flags 0x3F: arbitrary tag follows. Version bits 0 mean no transform,
        # except glyf and loca where version 3 means no transform.
        ver = 3 if tag in (b"glyf", b"loca") else 0
        directory += bytes([0x3F | (ver << 6)]) + tag + base128(tlen)
        stream += data[toff : toff + tlen]
    coll = struct.pack(">I", 0x00010000) + u255(len(fonts))
    for flavor, idx in fonts:
        coll += u255(len(idx)) + flavor
        for tag, ti in idx:
            coll += u255(ti)
    compressed = brotli.compress(stream)
    header_len = 48
    body = directory + coll + compressed
    total = header_len + len(body)
    total += (-total) % 4
    # Header fields per the WOFF2 Recommendation section 2.
    hdr = (
        b"wOF2"
        + struct.pack(">I", 0x74746366)
        + struct.pack(">I", total)
        + struct.pack(">H", len(entries))
        + struct.pack(">H", 0)
        + struct.pack(">I", len(data))
        + struct.pack(">I", len(compressed))
        + struct.pack(">HH", 1, 0)
        + struct.pack(">IIIII", 0, 0, 0, 0, 0)
    )
    out = hdr + body
    out += b"\0" * (total - len(out))
    open(dst, "wb").write(out)


def woff2_bomb(dst):
    """Writes a WOFF2 file whose directory promises 16 bytes but whose Brotli
    stream holds 8 MiB of zeros: a reader must stop at the promised size."""
    directory = bytes([0x3F]) + b"DSIG" + base128(16)
    compressed = brotli.compress(b"\0" * (8 << 20))
    body = directory + compressed
    total = 48 + len(body)
    total += (-total) % 4
    hdr = (
        b"wOF2"
        + struct.pack(">I", 0x00010000)
        + struct.pack(">I", total)
        + struct.pack(">H", 1)
        + struct.pack(">H", 0)
        + struct.pack(">I", 12 + 16 + 16)
        + struct.pack(">I", len(compressed))
        + struct.pack(">HH", 1, 0)
        + struct.pack(">IIIII", 0, 0, 0, 0, 0)
    )
    out = hdr + body
    out += b"\0" * (total - len(out))
    open(dst, "wb").write(out)


if __name__ == "__main__":
    for name in ("truetype.ttf", "cff.otf", "cff2.otf", "NotoSans-Subset-Regular.ttf"):
        stem = name.rsplit(".", 1)[0]
        wrap(name, stem + ".woff", "woff")
        wrap(name, stem + ".woff2", "woff2")
    wrap("truetype.ttf", "truetype-untransformed.woff2", "woff2", transform=False)
    wrap("NotoSans-Subset-Regular.ttf", "NotoSans-Subset-Regular-untransformed.woff2", "woff2", transform=False)
    wrap("NotoSans-Subset-Regular.ttf", "NotoSans-Subset-Regular-hmtx.woff2", "woff2", hmtx=True)
    woff2_collection("collection.ttc", "collection.woff2")
    woff2_bomb("bomb.woff2")
