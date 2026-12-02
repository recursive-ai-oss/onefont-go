// Package fonttest builds tiny synthetic fonts for tests and examples. The
// fonts are valid enough to exercise every reader, and small enough to read
// as a whole. It is not part of the public API.
package fonttest

import (
	"encoding/binary"
	"sort"
)

// Table is one named table of a font under construction.
type Table struct {
	Tag  string
	Data []byte
}

// Assemble writes an sfnt with the given version tag (0x00010000 or 'OTTO')
// and tables in tag order. Table data is 4-byte aligned. Checksums are left 0:
// readers do not verify them.
func Assemble(version uint32, tables []Table) []byte {
	ts := append([]Table(nil), tables...)
	sort.Slice(ts, func(i, j int) bool { return ts[i].Tag < ts[j].Tag })
	n := len(ts)
	b := binary.BigEndian.AppendUint32(nil, version)
	b = binary.BigEndian.AppendUint16(b, uint16(n))
	b = append(b, 0, 0, 0, 0, 0, 0) // searchRange, entrySelector, rangeShift
	off := 12 + 16*n
	var body []byte
	for _, t := range ts {
		b = append(b, t.Tag...)
		b = binary.BigEndian.AppendUint32(b, 0)
		b = binary.BigEndian.AppendUint32(b, uint32(off+len(body)))
		b = binary.BigEndian.AppendUint32(b, uint32(len(t.Data)))
		body = append(body, t.Data...)
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
	}
	return append(b, body...)
}

// Collection joins sfnt fonts into a TrueType Collection. Table offsets inside
// each font are rebased to the collection file.
func Collection(fonts ...[]byte) []byte {
	hdr := 12 + 4*len(fonts)
	out := append([]byte("ttcf"), 0, 1, 0, 0)
	out = binary.BigEndian.AppendUint32(out, uint32(len(fonts)))
	pos := hdr
	for _, f := range fonts {
		out = binary.BigEndian.AppendUint32(out, uint32(pos))
		pos += len(f)
	}
	for i, f := range fonts {
		f = append([]byte(nil), f...)
		base := hdr
		for j := range i {
			base += len(fonts[j])
		}
		n := int(binary.BigEndian.Uint16(f[4:]))
		for k := range n {
			p := 12 + 16*k + 8
			binary.BigEndian.PutUint32(f[p:], binary.BigEndian.Uint32(f[p:])+uint32(base))
		}
		out = append(out, f...)
	}
	return out
}

func u16(v int) []byte { return binary.BigEndian.AppendUint16(nil, uint16(v)) }
func u32(v int) []byte { return binary.BigEndian.AppendUint32(nil, uint32(v)) }

func cat(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func head(upem, locaFormat int) []byte {
	return cat(u32(0x00010000), u32(0), u32(0), u32(0x5F0F3CF5), u16(0), u16(upem),
		make([]byte, 16),                     // created, modified
		u16(0), u16(0), u16(1000), u16(1000), // bbox
		u16(0), u16(8), u16(2), u16(locaFormat), u16(0))
}

func hhea(numHMetrics int) []byte {
	return cat(u32(0x00010000), u16(800), u16(0xFFFF&-200), u16(90), // ascender, descender, lineGap
		u16(1000), make([]byte, 22), u16(numHMetrics))
}

func maxp(numGlyphs int) []byte { return cat(u32(0x00005000), u16(numGlyphs)) }

func nameTable(records []NameRec) []byte {
	var recs, strs []byte
	for _, r := range records {
		recs = cat(recs, u16(r.Platform), u16(r.Encoding), u16(r.Language), u16(r.ID), u16(len(r.Bytes)), u16(len(strs)))
		strs = append(strs, r.Bytes...)
	}
	return cat(u16(0), u16(len(records)), u16(6+12*len(records)), recs, strs)
}

// NameRec is a raw name record.
type NameRec struct {
	Platform, Encoding, Language, ID int
	Bytes                            []byte
}

// UTF16 encodes s as UTF-16BE for the name table; s must be BMP text.
func UTF16(s string) []byte {
	var b []byte
	for _, r := range s {
		b = binary.BigEndian.AppendUint16(b, uint16(r))
	}
	return b
}

func os2(version int) []byte {
	b := cat(u16(version), u16(500), u16(700), u16(5), u16(0),
		u16(650), u16(600), u16(0), u16(75), // subscript size, offset
		u16(650), u16(600), u16(0), u16(0xFFFF&-350), // superscript
		u16(50), u16(300), // strikeout size, position
		u16(0), make([]byte, 10), make([]byte, 16), []byte("TEST"),
		u16(0x40|0x20), u16(32), u16(126), u16(750), u16(0xFFFF&-250), u16(100), u16(900), u16(200))
	if version >= 2 {
		b = cat(b, u32(0), u32(0), u16(520), u16(710), u16(0), u16(32), u16(0))
	}
	return b
}

func post(underPos, underThick int) []byte {
	return cat(u32(0x00030000), u32(0), u16(underPos), u16(underThick), u32(0), u32(0), u32(0), u32(0), u32(0))
}

// cmap4 builds a format 4 subtable mapping each code to its glyph with one
// segment per code (delta form), plus the final 0xFFFF segment.
func cmap4(m map[int]int) []byte {
	var codes []int
	for c := range m {
		codes = append(codes, c)
	}
	sort.Ints(codes)
	segs := len(codes) + 1
	var ends, starts, deltas, ranges []byte
	for _, c := range codes {
		ends, starts = cat(ends, u16(c)), cat(starts, u16(c))
		deltas = cat(deltas, u16((m[c]-c)&0xFFFF))
		ranges = cat(ranges, u16(0))
	}
	ends, starts, deltas, ranges = cat(ends, u16(0xFFFF)), cat(starts, u16(0xFFFF)), cat(deltas, u16(1)), cat(ranges, u16(0))
	body := cat(u16(2*segs), u16(0), u16(0), u16(0), ends, u16(0), starts, deltas, ranges)
	return cat(u16(4), u16(6+len(body)), u16(0), body)
}

func cmap12(m map[int]int) []byte {
	var codes []int
	for c := range m {
		codes = append(codes, c)
	}
	sort.Ints(codes)
	var groups []byte
	for _, c := range codes {
		groups = cat(groups, u32(c), u32(c), u32(m[c]))
	}
	return cat(u16(12), u16(0), u32(16+len(groups)), u32(0), u32(len(codes)), groups)
}

// CmapSub is one cmap encoding record and its subtable bytes.
type CmapSub struct {
	Plat, Enc int
	Data      []byte
}

func cmapTable(subs ...CmapSub) []byte {
	hdr := cat(u16(0), u16(len(subs)))
	off := 4 + 8*len(subs)
	var body []byte
	for _, s := range subs {
		hdr = cat(hdr, u16(s.Plat), u16(s.Enc), u32(off+len(body)))
		body = append(body, s.Data...)
	}
	return cat(hdr, body)
}

func kern0(pairs [][3]int) []byte {
	var p []byte
	for _, k := range pairs {
		p = cat(p, u16(k[0]), u16(k[1]), u16(k[2]))
	}
	return cat(u16(0), u16(1), u16(0), u16(14+len(p)), u16(1), u16(len(pairs)), u16(0), u16(0), u16(0), p)
}
