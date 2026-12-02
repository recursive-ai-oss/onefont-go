package onefont

// Metrics holds the vertical and decoration metrics a font states, each in
// font units exactly as its table field stores it. A field whose table is
// missing or too short is 0.
type Metrics struct {
	UnitsPerEm int // head.unitsPerEm
	NumGlyphs  int // maxp.numGlyphs

	Ascender  int // hhea.ascender
	Descender int // hhea.descender; negative below the baseline
	LineGap   int // hhea.lineGap

	Weight      int // OS/2.usWeightClass
	Width       int // OS/2.usWidthClass
	TypoAscent  int // OS/2.sTypoAscender
	TypoDescent int // OS/2.sTypoDescender
	TypoLineGap int // OS/2.sTypoLineGap
	WinAscent   int // OS/2.usWinAscent
	WinDescent  int // OS/2.usWinDescent
	XHeight     int // OS/2.sxHeight; 0 below OS/2 version 2
	CapHeight   int // OS/2.sCapHeight; 0 below OS/2 version 2

	StrikeoutPosition  int     // OS/2.yStrikeoutPosition
	StrikeoutSize      int     // OS/2.yStrikeoutSize
	SubscriptYOffset   int     // OS/2.ySubscriptYOffset
	SuperscriptYOffset int     // OS/2.ySuperscriptYOffset
	UnderlinePosition  int     // post.underlinePosition
	UnderlineThickness int     // post.underlineThickness
	ItalicAngle        float64 // post.italicAngle in degrees, counter-clockwise from the vertical
	IsFixedPitch       bool    // post.isFixedPitch is nonzero
	UseTypoMetrics     bool    // OS/2.fsSelection bit 7
	// IsBold is true when OS/2.fsSelection bit 5 or head.macStyle bit 0 is
	// set, or the font has an OS/2 table whose usWeightClass is 600 or more.
	// IsItalic is true when OS/2.fsSelection bit 0 (italic) or bit 9
	// (oblique) or head.macStyle bit 1 is set. They are the font's own
	// fields: an instance of a variable font is as bold as the font is.
	IsItalic, IsBold bool
}

// Metrics reads the metric fields from head, hhea, OS/2 and post. It is cheap
// and does not cache; call it once and keep the value.
func (f *Face) Metrics() Metrics {
	m := Metrics{UnitsPerEm: f.upem, NumGlyphs: f.numGlyphs}
	if len(f.hhea) >= 36 {
		m.Ascender, m.Descender, m.LineGap = i16(f.hhea, 4), i16(f.hhea, 6), i16(f.hhea, 8)
	}
	macStyle := u16(f.head, 44)
	m.IsBold, m.IsItalic = macStyle&1 != 0, macStyle&2 != 0
	if o := f.os2; len(o) >= 68 {
		m.Weight, m.Width = u16(o, 4), u16(o, 6)
		m.SubscriptYOffset, m.SuperscriptYOffset = i16(o, 16), i16(o, 24)
		m.StrikeoutSize, m.StrikeoutPosition = i16(o, 26), i16(o, 28)
		sel := u16(o, 62)
		m.IsItalic = m.IsItalic || sel&0x201 != 0
		m.IsBold = m.IsBold || sel&0x20 != 0 || m.Weight >= 600
		m.UseTypoMetrics = sel&0x80 != 0
		m.TypoAscent, m.TypoDescent, m.TypoLineGap = i16(o, 68), i16(o, 70), i16(o, 72)
		m.WinAscent, m.WinDescent = u16(o, 74), u16(o, 76)
		if u16(o, 0) >= 2 && len(o) >= 90 {
			m.XHeight, m.CapHeight = i16(o, 86), i16(o, 88)
		}
	}
	if len(f.post) >= 16 {
		m.ItalicAngle = float64(i32(f.post, 4)) / 65536
		m.UnderlinePosition, m.UnderlineThickness = i16(f.post, 8), i16(f.post, 10)
		m.IsFixedPitch = u32(f.post, 12) != 0
	}
	return m
}

// HMetrics returns a glyph's advance width and left side bearing from hmtx.
// Glyphs at or after hhea.numberOfHMetrics share the last advance and read
// their bearing from the trailing array (OpenType hmtx). A glyph the table
// does not reach, or a font without hmtx, gives 0 for what is missing.
func (f *Face) HMetrics(g GlyphID) (advance, lsb int) {
	n := min(f.numHMetrics, len(f.hmtx)/4)
	i := int(g)
	if i < n {
		return u16(f.hmtx, 4*i), i16(f.hmtx, 4*i+2)
	}
	if n > 0 {
		advance = u16(f.hmtx, 4*(n-1))
	}
	// The side-bearing array starts after numberOfHMetrics full records.
	return advance, i16(f.hmtx, 4*f.numHMetrics+2*(i-f.numHMetrics))
}

// Advance returns the glyph's horizontal advance in font units.
func (f *Face) Advance(g GlyphID) int {
	a, _ := f.HMetrics(g)
	return a
}
