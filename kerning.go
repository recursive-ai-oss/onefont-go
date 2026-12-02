package onefont

import (
	"sync"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/ucd"
)

// Kerning returns the adjustment the face gives the glyph pair (left, right)
// when the two are set next to each other, left to right, in the Latin script
// with the default features: the left glyph's advance with kerning on minus
// its advance with kerning off, in font units. Negative values tighten the
// pair.
//
// The source is the font's GPOS "kern" feature or, for a font whose GPOS has
// none for Latin, its legacy kern table. The shaper splits a legacy value
// between the left glyph's advance and the right glyph's offset, so for such
// a font the result is the left half of the table's value. A pair the font
// does not adjust gives 0, as does a glyph ID the font does not have.
// Substitution is not applied: the glyphs are taken as they are, so ask
// about the glyphs the characters map to, not about a ligature's parts.
//
// Kerning uses a pooled [Shaper]; a caller measuring many pairs of one font
// can call [Shaper.Kerning] on a Shaper of its own, which keeps the lookup
// plan between calls.
func (f *Face) Kerning(left, right GlyphID) int32 { return kerningPooled(f, left, right) }

// Kerning returns the pair adjustment at the instance: as [Face.Kerning], in
// font units at the instance's design.
func (in *Instance) Kerning(left, right GlyphID) int32 { return kerningPooled(in, left, right) }

func kerningPooled(font Font, left, right GlyphID) int32 {
	s, _ := kerningShapers.Get().(*Shaper)
	if s == nil {
		s = NewShaper()
	}
	k := s.Kerning(font, left, right)
	kerningShapers.Put(s)
	return k
}

var kerningShapers sync.Pool

// Kerning returns the pair adjustment of a glyph pair as [Face.Kerning]
// defines it, for any [Font], reusing the Shaper's lookup plans. A nil font
// gives 0.
func (s *Shaper) Kerning(font Font, left, right GlyphID) int32 {
	if s.glyphFn == nil {
		s.init()
	}
	if font == nil {
		return 0
	}
	face, inst := font.shapeFont()
	if face == nil || int(left) >= face.numGlyphs || int(right) >= face.numGlyphs {
		return 0
	}
	on := s.pairAdvance(face, inst, left, right, true)
	off := s.pairAdvance(face, inst, left, right, false)
	return on - off
}

// pairAdvance positions the two glyphs with the Latin plan, with or without
// kerning, and returns the first glyph's advance.
func (s *Shaper) pairAdvance(face *Face, inst *Instance, left, right GlyphID, kern bool) int32 {
	s.face, s.inst = face, inst
	s.params = shapeParams{features: s.params.features[:0]}
	if !kern {
		s.params.features = append(s.params.features, Feature{Tag: MakeTag("kern"), Value: 0})
	}
	e := s.plan(ucd.Script_Latn, otlayout.LTR)
	sh := s.shaper(shaperKindOf(ucd.Script_Latn))
	c := &e.ctx
	c.Glyph, c.Covers = s.glyphFn, s.coversFn

	b := &s.buf
	b.Reset()
	b.Dir = otlayout.LTR
	b.Add(0, uint32(left), 0)
	b.Add(0, uint32(right), 1)
	b.InitGlyphProps(c.GDEF)
	b.SetMask(e.plan.GlobalMask())
	sh.Setup(c, e.plan, b)
	b.PreparePositions()
	for i, g := range b.ID {
		b.Ax[i] = s.advance(g)
	}
	if e.kernless && !e.kernOff {
		s.legacyKern()
	}
	e.plan.ApplyGPOS(b)
	return b.Ax[0]
}
