package onefont

// Metrics holds the vertical and decoration metrics a font states, each in
// font units exactly as its table field stores it. A field whose table is
// missing or too short is 0.
type Metrics struct {
	UnitsPerEm int32 // head.unitsPerEm
	NumGlyphs  int   // maxp.numGlyphs

	Ascender  int32 // hhea.ascender
	Descender int32 // hhea.descender; negative below the baseline
	LineGap   int32 // hhea.lineGap

	Weight      int   // OS/2.usWeightClass
	Width       int   // OS/2.usWidthClass
	TypoAscent  int32 // OS/2.sTypoAscender
	TypoDescent int32 // OS/2.sTypoDescender
	TypoLineGap int32 // OS/2.sTypoLineGap
	WinAscent   int32 // OS/2.usWinAscent
	WinDescent  int32 // OS/2.usWinDescent
	XHeight     int32 // OS/2.sxHeight; 0 below OS/2 version 2
	CapHeight   int32 // OS/2.sCapHeight; 0 below OS/2 version 2

	StrikeoutPosition  int32   // OS/2.yStrikeoutPosition
	StrikeoutSize      int32   // OS/2.yStrikeoutSize
	SubscriptYOffset   int32   // OS/2.ySubscriptYOffset
	SuperscriptYOffset int32   // OS/2.ySuperscriptYOffset
	UnderlinePosition  int32   // post.underlinePosition
	UnderlineThickness int32   // post.underlineThickness
	ItalicAngle        float32 // post.italicAngle in degrees, counter-clockwise from the vertical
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
	m := Metrics{UnitsPerEm: int32(f.upem), NumGlyphs: f.numGlyphs}
	if len(f.hhea) >= 36 {
		m.Ascender, m.Descender, m.LineGap = int32(i16(f.hhea, 4)), int32(i16(f.hhea, 6)), int32(i16(f.hhea, 8))
	}
	macStyle := u16(f.head, 44)
	m.IsBold, m.IsItalic = macStyle&1 != 0, macStyle&2 != 0
	if o := f.os2; len(o) >= 68 {
		m.Weight, m.Width = u16(o, 4), u16(o, 6)
		m.SubscriptYOffset, m.SuperscriptYOffset = int32(i16(o, 16)), int32(i16(o, 24))
		m.StrikeoutSize, m.StrikeoutPosition = int32(i16(o, 26)), int32(i16(o, 28))
		sel := u16(o, 62)
		m.IsItalic = m.IsItalic || sel&0x201 != 0
		m.IsBold = m.IsBold || sel&0x20 != 0 || m.Weight >= 600
		m.UseTypoMetrics = sel&0x80 != 0
		m.TypoAscent, m.TypoDescent, m.TypoLineGap = int32(i16(o, 68)), int32(i16(o, 70)), int32(i16(o, 72))
		m.WinAscent, m.WinDescent = int32(u16(o, 74)), int32(u16(o, 76))
		if u16(o, 0) >= 2 && len(o) >= 90 {
			m.XHeight, m.CapHeight = int32(i16(o, 86)), int32(i16(o, 88))
		}
	}
	if len(f.post) >= 16 {
		m.ItalicAngle = float32(float64(i32(f.post, 4)) / 65536)
		m.UnderlinePosition, m.UnderlineThickness = int32(i16(f.post, 8)), int32(i16(f.post, 10))
		m.IsFixedPitch = u32(f.post, 12) != 0
	}
	return m
}

// HMetrics returns a glyph's advance width and left side bearing from hmtx.
// Glyphs at or after hhea.numberOfHMetrics share the last advance and read
// their bearing from the trailing array (OpenType hmtx). A glyph the table
// does not reach, or a font without hmtx, gives 0 for what is missing.
func (f *Face) HMetrics(g GlyphID) (advance, lsb int32) {
	n := min(f.numHMetrics, len(f.hmtx)/4)
	i := int(g)
	if i < n {
		return int32(u16(f.hmtx, 4*i)), int32(i16(f.hmtx, 4*i+2))
	}
	if n > 0 {
		advance = int32(u16(f.hmtx, 4*(n-1)))
	}
	// The side-bearing array starts after numberOfHMetrics full records.
	return advance, int32(i16(f.hmtx, 4*f.numHMetrics+2*(i-f.numHMetrics)))
}

// Advance returns the glyph's horizontal advance in font units.
func (f *Face) Advance(g GlyphID) int32 {
	a, _ := f.HMetrics(g)
	return a
}
