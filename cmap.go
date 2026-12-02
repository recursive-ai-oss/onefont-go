package onefont

import (
	"sort"
	"sync/atomic"
)

// cmapTable is the subtable chosen at load for Unicode lookups, plus the
// format 14 subtable when the font has one.
type cmapTable struct {
	sub     []byte // chosen subtable, from its first byte to the end of cmap
	format  int
	symbol  bool   // Windows symbol encoding (3, 0): also try U+F000 + code
	uvs     []byte // format 14 subtable, or nil
	records int    // encoding records read
}

// cmap formats this package can look up. Format 2 (legacy CJK double-byte
// encodings) maps no Unicode text and is left out.
func cmapFormatSupported(format int) bool {
	switch format {
	case 0, 4, 6, 10, 12, 13:
		return true
	}
	return false
}

// readCmap picks the Unicode subtable using the order the cmap specification
// recommends: Windows UCS-4 (3, 10), Unicode full repertoire (0, 4 and 0, 6),
// Windows BMP (3, 1), other Unicode-platform encodings, then Windows symbol
// (3, 0). A damaged cmap leaves the table empty; every lookup then gives
// glyph 0.
func (f *Face) readCmap() {
	t := f.Table(TagCmap)
	if len(t) < 4 {
		return
	}
	n := min(u16(t, 2), (len(t)-4)/8)
	bestRank := 99
	for i := range n {
		r := 4 + 8*i
		plat, enc, off := u16(t, r), u16(t, r+2), u32(t, r+4)
		if !have(t, off, 4) {
			continue
		}
		format := u16(t, off)
		if format == 14 && plat == PlatformUnicode && enc == 5 {
			if f.cmap.uvs == nil && have(t, off, 10) {
				f.cmap.uvs = t[off:]
			}
			continue
		}
		if !cmapFormatSupported(format) || !validSubtable(t[off:], format) {
			continue
		}
		rank := 99
		switch {
		case plat == PlatformWindows && enc == 10:
			rank = 0
		case plat == PlatformUnicode && (enc == 4 || enc == 6):
			rank = 1
		case plat == PlatformWindows && enc == 1:
			rank = 2
		case plat == PlatformUnicode && enc != 5:
			rank = 3
		case plat == PlatformWindows && enc == 0:
			rank = 4
		}
		if rank < bestRank {
			bestRank = rank
			f.cmap.sub, f.cmap.format = t[off:], format
			f.cmap.symbol = rank == 4
		}
	}
	f.cmap.records = n
}

// validSubtable checks that a subtable's fixed arrays lie inside the table,
// so lookups can index without further checks beyond the glyph arrays.
func validSubtable(s []byte, format int) bool {
	switch format {
	case 0:
		return len(s) >= 262
	case 4:
		if len(s) < 16 {
			return false
		}
		segX2 := u16(s, 6)
		return segX2%2 == 0 && segX2 > 0 && len(s) >= 16+4*segX2
	case 6:
		return len(s) >= 10 && have(s, 10, 2*u16(s, 8))
	case 10:
		return len(s) >= 20 && have(s, 20, 2*u32(s, 16))
	case 12, 13:
		return len(s) >= 16 && have(s, 16, 12*u32(s, 12))
	}
	return false
}

// GlyphIndex maps a code point to a glyph using the face's best Unicode
// subtable (see Parse for the preference). It returns 0, the .notdef glyph,
// when the font maps nothing for r, including negative and out-of-range
// values and supplementary-plane code points when only a BMP subtable
// exists.
func (f *Face) GlyphIndex(r rune) GlyphID {
	if uint32(r) < 0x10000 {
		// Basic Multilingual Plane: answered from a 256-code-point page that
		// is built on first use, so a text costs one table search per page
		// rather than one per character.
		c := f.cmapCache.Load()
		if c == nil && f.cmapCold.Add(1) <= cmapColdLookups {
			// A face that is parsed to look up a character or two never
			// builds a page.
			return f.glyphIndexSlow(r)
		}
		if c != nil {
			if p := c[r>>8].Load(); p != nil {
				return GlyphID(p[r&0xFF])
			}
		}
		return GlyphID(f.cmapPage(int(r >> 8))[r&0xFF])
	}
	return f.glyphIndexSlow(r)
}

// glyphIndexSlow reads the subtable itself.
func (f *Face) glyphIndexSlow(r rune) GlyphID {
	if r < 0 || r > 0x10FFFF {
		return 0
	}
	g := f.cmap.lookup(int(r))
	if g == 0 && f.cmap.symbol && r < 0x100 {
		g = f.cmap.lookup(0xF000 + int(r))
	}
	return GlyphID(g)
}

// cmapColdLookups is how many lookups a face answers from the subtable before
// it starts building pages.
const cmapColdLookups = 16

// cmapPages caches the glyphs of BMP code points, 256 at a time. Pages are
// filled on demand and never change afterwards; two goroutines that fill the
// same page build equal copies, and either may win. The most a face holds is
// 128 KiB.
type cmapPages [256]atomic.Pointer[[256]uint16]

func (f *Face) cmapPage(hi int) *[256]uint16 {
	pages := f.cmapCache.Load()
	if pages == nil {
		pages = new(cmapPages)
		if !f.cmapCache.CompareAndSwap(nil, pages) {
			pages = f.cmapCache.Load()
		}
	}
	if p := pages[hi].Load(); p != nil {
		return p
	}
	p := new([256]uint16)
	for i := range p {
		p[i] = uint16(f.glyphIndexSlow(rune(hi<<8 | i)))
	}
	pages[hi].Store(p)
	return p
}

func (c *cmapTable) lookup(r int) int {
	s := c.sub
	switch c.format {
	case 0:
		if r < 256 {
			return u8(s, 6+r)
		}
	case 4:
		return lookup4(s, r)
	case 6:
		if i := r - u16(s, 6); i >= 0 && i < u16(s, 8) {
			return u16(s, 10+2*i)
		}
	case 10:
		if i := r - u32(s, 12); i >= 0 && i < u32(s, 16) {
			return u16(s, 20+2*i)
		}
	case 12, 13:
		// Groups are sorted by start code; find the last group starting at or
		// before r and test its end.
		n := u32(s, 12)
		// Written out rather than with sort.Search: it runs once per character.
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			if u32(s, 16+12*m) > r {
				hi = m
			} else {
				lo = m + 1
			}
		}
		i := lo
		if i == 0 {
			return 0
		}
		g := 16 + 12*(i-1)
		start, end, gid := u32(s, g), u32(s, g+4), u32(s, g+8)
		if r > end {
			return 0
		}
		if c.format == 13 {
			return gid & 0xFFFF
		}
		if v := gid + r - start; v <= 0xFFFF {
			return v
		}
	}
	return 0
}

// lookup4 handles format 4: segments sorted by end code, with idDelta and
// idRangeOffset arrays (cmap format 4).
func lookup4(s []byte, r int) int {
	if r > 0xFFFF {
		return 0
	}
	segs := u16(s, 6) / 2
	// Arrays: endCode at 14, then a pad, startCode, idDelta, idRangeOffset.
	// validSubtable checked that all four lie inside s, so the slices below
	// need no further checks; the binary search is written out because this
	// runs once per character.
	endOff, startOff := 14, 16+2*segs
	deltaOff, rangeOff := startOff+2*segs, startOff+4*segs
	end := s[endOff : endOff+2*segs]
	lo, hi := 0, segs
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if int(end[2*m])<<8|int(end[2*m+1]) >= r {
			hi = m
		} else {
			lo = m + 1
		}
	}
	i := lo
	if i == segs {
		return 0
	}
	start := u16(s, startOff+2*i)
	if r < start {
		return 0
	}
	delta, ro := u16(s, deltaOff+2*i), u16(s, rangeOff+2*i)
	if ro == 0 {
		return (r + delta) & 0xFFFF
	}
	// idRangeOffset is relative to its own address.
	g := u16(s, rangeOff+2*i+ro+2*(r-start))
	if g == 0 {
		return 0
	}
	return (g + delta) & 0xFFFF
}

// GlyphIndexVariation maps a base character followed by a variation selector
// (U+FE00 to U+FE0F, U+E0100 to U+E01EF) through the format 14 subtable.
// ok is false when the font has no such sequence. For a default sequence the
// glyph is the one GlyphIndex gives the base; a non-default sequence gives
// its own glyph.
func (f *Face) GlyphIndexVariation(r, selector rune) (g GlyphID, ok bool) {
	s := f.cmap.uvs
	if s == nil || r < 0 || r > 0x10FFFF || selector < 0 || selector > 0xFFFFFF {
		return 0, false
	}
	n := min(u32(s, 6), (len(s)-10)/11)
	i := sort.Search(n, func(i int) bool { return u24(s, 10+11*i) >= int(selector) })
	if i == n || u24(s, 10+11*i) != int(selector) {
		return 0, false
	}
	rec := 10 + 11*i
	if off := u32(s, rec+3); off != 0 && have(s, off, 4) {
		// Default UVS: ranges of (start u24, additional count u8).
		cnt := min(u32(s, off), (len(s)-off-4)/4)
		j := sort.Search(cnt, func(j int) bool { return u24(s, off+4+4*j) > int(r) })
		if j > 0 {
			p := off + 4 + 4*(j-1)
			if int(r) <= u24(s, p)+u8(s, p+3) {
				return f.GlyphIndex(r), true
			}
		}
	}
	if off := u32(s, rec+7); off != 0 && have(s, off, 4) {
		// Non-default UVS: (unicode u24, glyph u16) pairs.
		cnt := min(u32(s, off), (len(s)-off-4)/5)
		j := sort.Search(cnt, func(j int) bool { return u24(s, off+4+5*j) >= int(r) })
		if j < cnt && u24(s, off+4+5*j) == int(r) {
			return GlyphID(u16(s, off+4+5*j+3)), true
		}
	}
	return 0, false
}
