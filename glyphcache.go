package onefont

import "sync/atomic"

// maxGlyphWork is what one face, or one instance, spends on glyph programs to
// shape text: charstring operators, variation regions and, for TrueType
// glyphs, the points and variation data read. Each glyph is worked out once,
// so the fonts in use stay far below it; a font with many glyphs that each run
// for long, or that share one long glyph, reaches it, and its remaining glyphs
// keep their default advance and have no box.
const maxGlyphWork = 1 << 26

// glyphBox is the box of a glyph's outline; ok is false without one.
type glyphBox struct {
	x0, y0, x1, y1 int32
	ok             bool
}

// glyphCache keeps what shaping works out from a glyph's program. It is safe
// for concurrent use.
type glyphCache struct {
	spent    atomic.Int64
	advances [256]atomic.Pointer[[256]atomic.Uint64] // bit 32 marks a value
	boxes    [256]atomic.Pointer[[256]atomic.Pointer[glyphBox]]
}

func glyphCacheOf(p *atomic.Pointer[glyphCache]) *glyphCache {
	if c := p.Load(); c != nil {
		return c
	}
	p.CompareAndSwap(nil, new(glyphCache))
	return p.Load()
}

func (c *glyphCache) advance(g GlyphID) (int32, bool) {
	if p := c.advances[g>>8].Load(); p != nil {
		v := p[g&0xFF].Load()
		return int32(uint32(v)), v != 0
	}
	return 0, false
}

func (c *glyphCache) setAdvance(g GlyphID, d int32) {
	at := &c.advances[g>>8]
	if at.Load() == nil {
		at.CompareAndSwap(nil, new([256]atomic.Uint64))
	}
	at.Load()[g&0xFF].Store(1<<32 | uint64(uint32(d)))
}

func (c *glyphCache) box(g GlyphID) *glyphBox {
	if p := c.boxes[g>>8].Load(); p != nil {
		return p[g&0xFF].Load()
	}
	return nil
}

func (c *glyphCache) setBox(g GlyphID, b *glyphBox) {
	at := &c.boxes[g>>8]
	if at.Load() == nil {
		at.CompareAndSwap(nil, new([256]atomic.Pointer[glyphBox]))
	}
	at.Load()[g&0xFF].Store(b)
}
