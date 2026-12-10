package onefont

import (
	"unicode/utf8"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shaping"
	"recursiveai.org/go/onefont/internal/ucd"
)

// Plain text takes a short way through Shaper.Shape.
//
// Most text a program shapes is Latin, Greek, Cyrillic or CJK letters, digits
// and punctuation: no combining marks, no joiners, no variation selectors.
// For such a run the general path (normalise, map, run every lookup of the
// plan over every glyph) can only do three things: look characters up in the
// cmap, apply the font's single and ligature substitutions, and add pair
// kerning. shapeFast does exactly those, from per-face and per-plan caches,
// and gives the same Run. Whenever anything is outside that (a character
// that is not plain, a plan with lookups it cannot prove inert, an instance
// of a variable face), it gives up before changing the result and the
// general path shapes the run. See otlayout.Simple for the plan side.

const (
	runeUnknown uint8 = iota
	runePlain
	runeOther
)

// runeEntry is what the fast path knows about one BMP character for one face.
type runeEntry struct {
	glyph  uint32
	script ucd.Script
	state  uint8
}

// runeCache holds the entries of one face, in pages of 256 characters.
type runeCache struct {
	face  *Face
	pages [256]*[256]runeEntry
	used  uint64
}

const runeCacheFaces = 4

func (s *Shaper) runeCache(f *Face) *runeCache {
	var victim *runeCache
	slot := 0
	for i, c := range s.rcaches {
		if c == nil {
			slot, victim = i, nil
			break
		}
		if c.face == f {
			s.tick++
			c.used = s.tick
			return c
		}
		if victim == nil || c.used < victim.used {
			slot, victim = i, c
		}
	}
	c := &runeCache{face: f}
	s.tick++
	c.used = s.tick
	s.rcaches[slot] = c
	return c
}

func (c *runeCache) entry(r rune) *runeEntry {
	pg := c.pages[r>>8]
	if pg == nil {
		pg = new([256]runeEntry)
		c.pages[r>>8] = pg
	}
	e := &pg[r&0xFF]
	if e.state == runeUnknown {
		c.fill(e, r)
	}
	return e
}

func (c *runeCache) fill(e *runeEntry, r rune) {
	e.state = runeOther
	sc, ok := plainRune(r)
	if !ok {
		return
	}
	g := c.face.GlyphIndex(r)
	if g == 0 || int(g) >= c.face.numGlyphs {
		return
	}
	e.glyph, e.script, e.state = uint32(g), sc, runePlain
}

// plainRune reports whether r takes part in plain runs: a character that is
// not a mark, a joiner or other format character, a control, or a letter of
// a script with a shaper of its own, that the normaliser leaves alone when the
// face has its glyph, and that no step of the general path treats specially.
// It returns the character's script.
func plainRune(r rune) (ucd.Script, bool) {
	if r < 0x20 || r >= 0x7F && r < 0xA0 || r >= 0xD800 && r < 0xE000 || r >= 0x10000 {
		return 0, false
	}
	if shaping.IsDefaultIgnorable(r) || ucd.CombiningClass(r) != 0 {
		return 0, false
	}
	switch ucd.GeneralCategoryOf(r) {
	case ucd.GC_Mn, ucd.GC_Mc, ucd.GC_Me, ucd.GC_Cf, ucd.GC_Cc, ucd.GC_Cs, ucd.GC_Zl, ucd.GC_Zp, ucd.GC_Co:
		return 0, false
	}
	switch ucd.BidiClassOf(r) {
	case ucd.BC_R, ucd.BC_AL, ucd.BC_AN:
		return 0, false
	}
	sc := ucd.ScriptOf(r)
	if shaperKindOf(sc) != kindDefault {
		return 0, false
	}
	if sc == ucd.Script_Zyyy {
		// A run of such characters alone is shaped as Arabic when they are
		// used by Arabic.
		for _, x := range ucd.ScriptExtensionsOf(r) {
			if x == ucd.Script_Arab {
				return 0, false
			}
		}
	}
	return sc, true
}

// sized returns s with length n, reusing its storage when it is big enough.
func sized[T any](s []T, n int) []T {
	if cap(s) < n {
		// Some room to grow, so texts that lengthen a little at a time do not
		// allocate on every call.
		return make([]T, n, n+n/4+8)
	}
	return s[:n]
}

// shapeFast shapes text as a plain run and reports whether it could. When it
// reports false dst holds nothing useful.
func (s *Shaper) shapeFast(dst *Run, text string) bool {
	p := &s.params
	if len(text) == 0 || s.noFast || s.inst != nil || p.dir == DirectionRTL || p.graphemes || len(p.ranged) != 0 || s.face.morxTable() != nil {
		return false
	}
	rc := s.runeCache(s.face)
	ids := sized(s.fids, len(text))
	cl := sized(s.fcl, len(text))
	s.fids, s.fcl = ids, cl
	var found ucd.Script
	haveScript := false
	n := 0
	for off := 0; off < len(text); n++ {
		var e *runeEntry
		w := 1
		if c := text[off]; c < 0x80 {
			e = rc.entry(rune(c))
		} else {
			var r rune
			r, w = utf8.DecodeRuneInString(text[off:])
			if r >= 0x10000 {
				return false
			}
			e = rc.entry(r)
		}
		if e.state != runePlain {
			return false
		}
		ids[n], cl[n] = e.glyph, uint32(off)
		if !haveScript && scriptShapable(e.script) {
			found, haveScript = e.script, true
		}
		off += w
	}

	// The script and direction the general path would pick: plain characters
	// are never right to left, so automatic direction is left to right.
	var script ucd.Script = ucd.Script_Zyyy
	given := false
	if code := p.script; code != "" {
		script, given = scriptFromCode(code)
	}
	if !given {
		script = ucd.Script_Zyyy
		switch sc, ok := scriptFromCode(p.carried); {
		case haveScript:
			script = found
		case ok && scriptShapable(sc):
			script = sc
		}
	}
	if shaperKindOf(script) != kindDefault {
		return false
	}
	e := s.plan(script, otlayout.LTR)
	if e.fastState == fastUnknown {
		s.compileFast(e)
	}
	if e.fastState != fastOK {
		return false
	}

	ax := sized(dst.AdvanceX, n)
	dx := sized(dst.OffsetX, n)
	dy := sized(dst.OffsetY, n)
	dst.AdvanceX, dst.OffsetX, dst.OffsetY = ax, dx, dy
	m, ok := e.simple.Apply(ids[:n], cl[:n], ax, dx, dy)
	if !ok {
		return false
	}
	dst.Direction = DirectionLTR
	dst.Script = script.Code()
	dst.AdvanceX, dst.OffsetX, dst.OffsetY = ax[:m], dx[:m], dy[:m]
	dst.AdvanceY = sized(dst.AdvanceY, m)
	clear(dst.AdvanceY)
	gl := sized(dst.Glyphs, m)
	cs := sized(dst.Clusters, m)
	for i := range m {
		gl[i] = GlyphID(ids[i])
		cs[i] = int(cl[i])
	}
	dst.Glyphs, dst.Clusters = gl, cs
	if p.origins {
		dst.Origins = sized(dst.Origins, m)
		copy(dst.Origins, cs)
	}
	s.fastHits++
	return true
}

const (
	fastUnknown uint8 = iota
	fastOK
	fastNo
)

// compileFast decides, once per plan, whether plain runs can skip the
// general engine, and prepares what they need.
func (s *Shaper) compileFast(e *planEntry) {
	e.fastState = fastNo
	face := e.face
	h := otlayout.SimpleHooks{
		NumGlyphs: face.numGlyphs,
		Advance:   func(g uint32) int32 { return face.Advance(GlyphID(g)) },
	}
	if e.kernless && !e.kernOff {
		h.LegacyKern = func(a, b uint32) int32 { return face.LegacyKern(GlyphID(a), GlyphID(b)) }
	}
	if sp := e.plan.NewSimple(h); sp != nil {
		e.simple, e.fastState = sp, fastOK
	}
}
