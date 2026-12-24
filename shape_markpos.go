package onefont

import (
	"math"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/ucd"
)

// Placement of combining marks for faces that have no GPOS table.
//
// Such a face cannot attach marks to bases through anchors. The shaper then
// places each mark from the boxes of the glyphs, as Unicode's combining
// classes describe: a mark of class "above" sits over the base with a small
// gap, "below" under it, "attached" classes touch the base, and the left,
// centre and right classes line the mark up with the base's left edge, its
// middle or its advance edge. Marks stacked on one base take the box of the
// marks already placed into account, so a second accent rises above the
// first.

// markHoriz and markVert say how one combining class is placed.
type markHoriz uint8

const (
	hNone   markHoriz = iota // not placed: the mark stays where the pen is
	hCentre                  // centred on the base's advance
	hLeft                    // left edge of the mark at the base's origin
	hRight                   // right edge of the mark at the base's advance edge
	hDouble                  // centred on the base's advance edge: spans two bases
)

type markVert uint8

const (
	vNone     markVert = iota
	vAbove             // bottom of the mark at the top of the base
	vAboveGap          // as vAbove, with a gap of 1/16 em
	vBelow             // top of the mark at the bottom of the base
	vBelowGap          // as vBelow, with a gap of 1/16 em
)

// markPlacement returns how the mark r is placed. The Hebrew points (classes
// 10 to 26) and the Arabic and Syriac vowel signs (27 to 36) have classes of
// their own in the Unicode data; they are placed like the class of the side
// of the base they are written on.
func markPlacement(r rune) (markHoriz, markVert) {
	switch cc := shapeprep.CombiningClass(r); {
	case cc == 1, cc == 240:
		return hCentre, vNone
	case cc == 7, cc == 9, cc == 84, cc == 91:
		return hCentre, vNone
	case cc == 200:
		return hLeft, vBelow
	case cc == 202:
		return hCentre, vBelow
	case cc == 204:
		return hRight, vBelow
	case cc == 214:
		return hCentre, vAbove
	case cc == 216:
		return hRight, vAbove
	case cc == 218:
		return hLeft, vBelowGap
	case cc == 220:
		return hCentre, vBelowGap
	case cc == 222:
		return hRight, vBelowGap
	case cc == 228:
		return hLeft, vAboveGap
	case cc == 230:
		return hCentre, vAboveGap
	case cc == 232:
		return hRight, vAboveGap
	case cc == 233:
		return hDouble, vBelowGap
	case cc == 234:
		return hDouble, vAboveGap
	// Hebrew: points under the letter, the holam and sin dot on its left, the
	// shin dot on its right, the rafe touching the top.
	case cc >= 10 && cc <= 18, cc == 20, cc == 22:
		return hCentre, vBelowGap
	case cc == 19, cc == 25:
		return hLeft, vAboveGap
	case cc == 21:
		return hCentre, vNone
	case cc == 23:
		return hCentre, vAbove
	case cc == 24:
		return hRight, vAboveGap
	case cc == 26:
		return hCentre, vAboveGap
	// Arabic and Syriac: fathatan, dammatan, fatha, damma, shadda, sukun,
	// the superscript alef and the Syriac above-sign go above; kasratan and
	// kasra go below.
	case cc == 29, cc == 32:
		return hCentre, vBelowGap
	case cc >= 27 && cc <= 36:
		return hCentre, vAboveGap
	// Tibetan and Lao signs.
	case cc == 129, cc == 132, cc == 118:
		return hCentre, vBelowGap
	case cc == 130, cc == 122:
		return hCentre, vAboveGap
	}
	return hNone, vNone
}

// fallbackMarkShapers reports whether the shaper slot and script place marks
// from glyph boxes when the face has no GPOS table. The Indic, Universal
// Shaping Engine, Khmer, Myanmar, Thai, Lao, Tibetan and Hangul shapers
// leave marks where they stand, and so do N'Ko and Mongolian.
func fallbackMarkShapers(k shaperKind, script ucd.Script) bool {
	switch k {
	case kindDefault, kindHebrew:
		return true
	case kindArabic:
		return script == ucd.Script_Arab || script == ucd.Script_Syrc
	}
	return false
}

// glyphBox returns the box of glyph g: the header box of a TrueType glyph,
// the box of the outline's points otherwise. ok is false for a glyph with no
// outline.
func (s *Shaper) glyphBox(g uint32) (x0, y0, x1, y1 int32, ok bool) {
	f := s.face
	if f.format == OutlineTrueType && (s.inst == nil || s.inst.vt == nil || s.inst.vt.gvar == nil) {
		d, err := f.glyphData(int(g))
		if err != nil || len(d) < 10 {
			return 0, 0, 0, 0, false
		}
		return int32(int16(u16(d, 2))), int32(int16(u16(d, 4))), int32(int16(u16(d, 6))), int32(int16(u16(d, 8))), true
	}
	// Running a glyph program can cost a lot, and a text repeats its marks.
	at := &f.boxes
	if s.inst != nil {
		at = &s.inst.cache
	}
	c := glyphCacheOf(at)
	box := c.box(GlyphID(g))
	if box == nil {
		if c.spent.Load() >= maxGlyphWork {
			return 0, 0, 0, 0, false
		}
		box = s.outlineBox(GlyphID(g), c)
		c.setBox(GlyphID(g), box)
	}
	return box.x0, box.y0, box.x1, box.y1, box.ok
}

// outlineBox runs the program of glyph g and returns the box of its points.
func (s *Shaper) outlineBox(g GlyphID, c *glyphCache) *glyphBox {
	s.markPath.Reset()
	in := s.inst
	if in != nil && !in.active {
		in = nil
	}
	work, err := s.face.outline(g, &s.markPath, in)
	c.spent.Add(int64(work))
	if err != nil || len(s.markPath.Segments) == 0 {
		return &glyphBox{}
	}
	_, r := s.markPath.Bounds()
	return &glyphBox{int32(math.Floor(float64(r.MinX))), int32(math.Floor(float64(r.MinY))),
		int32(math.Ceil(float64(r.MaxX))), int32(math.Ceil(float64(r.MaxY))), true}
}

// placeMarks positions the combining marks of the buffer, which is in
// logical order, over their bases. rtl says the glyphs will be shown right to
// left, where a mark with no advance stands at the left edge of its base
// instead of after it. It runs once per shaped run, after substitution, and
// does nothing for a run without marks.
func (s *Shaper) placeMarks(rtl bool) {
	b := &s.buf
	n := b.Len()
	base := -1
	var advance int32
	var by0, by1, baseY0, baseY1 int32
	boxed := false
	lastClass := -1
	upem := int32(s.face.UnitsPerEm())
	gap := upem / 16
	for i := 0; i < n; i++ {
		p := b.Props[i]
		if p&otlayout.PropDefaultIgnorable != 0 {
			continue
		}
		if p&otlayout.PropMark == 0 {
			base, advance = i, b.Ax[i]
			// The box is read when a mark first needs it.
			boxed, lastClass = false, -1
			continue
		}
		if p&otlayout.PropSpacingMark != 0 {
			continue
		}
		orig := s.advance(b.ID[i])
		h, v := markPlacement(rune(b.Cp[i]))
		if base < 0 || h == hNone {
			// A mark with no class keeps its place but gives up its advance, so
			// it is drawn where it would have been.
			if !rtl {
				b.Dx[i] -= orig
			}
			continue
		}
		if !boxed {
			boxed, baseY0, baseY1 = true, 0, 0
			if _, y0, _, y1, ok := s.glyphBox(b.ID[base]); ok {
				baseY0, baseY1 = y0, y1
			}
			by0, by1 = baseY0, baseY1
		}
		// Marks of one class stack on each other; a mark of another class is
		// placed against the base alone.
		if cl := int(h)<<4 | int(v); cl != lastClass {
			by0, by1, lastClass = baseY0, baseY1, cl
		}
		var mx0, my0, mx1, my1 int32
		if x0, y0, x1, y1, ok := s.glyphBox(b.ID[i]); ok {
			mx0, my0, mx1, my1 = x0, y0, x1, y1
		}
		// The position of the mark's origin, from the base's origin. Integer
		// division truncates toward zero: the centre of an odd gap rounds
		// toward the mark's left edge.
		var x int32
		switch h {
		case hCentre:
			x = (advance-(mx1-mx0))/2 - mx0
		case hLeft:
			x = -mx0
		case hRight:
			x = advance - mx1
		case hDouble:
			x = advance - (mx1-mx0)/2 - mx0
		}
		var y int32
		switch v {
		case vAbove, vAboveGap:
			y = by1 - my0
			if v == vAboveGap {
				y += gap
			}
			if y < 0 {
				y >>= 1
			}
		case vBelow, vBelowGap:
			y = by0 - my1
			if v == vBelowGap {
				y -= gap
			}
			if y > 0 {
				y = 0
			}
		}
		if rtl {
			b.Dx[i] = x
		} else {
			b.Dx[i] = x - advance
		}
		b.Dy[i] = y
		// The next mark clears this one as well as the base.
		if v != vNone {
			by0 = min(by0, y+my0)
			by1 = max(by1, y+my1)
		}
	}
}
