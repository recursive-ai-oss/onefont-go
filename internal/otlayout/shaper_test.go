package otlayout

import ()

// This file is a small default shaper for tests: it maps characters through
// cmap and hmtx, runs the engine with the feature set a plain horizontal
// script uses, and returns glyphs in output order. It stands in for the
// shapers that will drive the engine for real.

type outGlyph struct {
	gid, cluster   uint32
	ax, ay, dx, dy int32
}

func isDefaultIgnorable(r rune) bool {
	switch {
	case r == 0xAD, r == 0x34F, r == 0x61C, r >= 0x115F && r <= 0x1160, r >= 0x17B4 && r <= 0x17B5,
		r >= 0x180B && r <= 0x180F, r >= 0x200B && r <= 0x200F, r >= 0x202A && r <= 0x202E,
		r >= 0x2060 && r <= 0x206F, r == 0x3164, r >= 0xFE00 && r <= 0xFE0F, r == 0xFEFF,
		r == 0xFFA0, r >= 0xFFF0 && r <= 0xFFF8, r >= 0x1BCA0 && r <= 0x1BCA3,
		r >= 0x1D173 && r <= 0x1D17A, r >= 0xE0000 && r <= 0xE0FFF:
		return true
	}
	return false
}

var mirrors = map[rune]rune{
	'(': ')', ')': '(', '<': '>', '>': '<', '[': ']', ']': '[', '{': '}', '}': '{',
	0xAB: 0xBB, 0xBB: 0xAB,
}

func shapeDefault(u *ucdData, f *testFont, text []rune, rtl bool, script, lang string, user []Feature, b *Buffer) []outGlyph {
	b.Reset()
	if rtl {
		b.Dir = RTL
	} else {
		b.Dir = LTR
	}
	gsub, gpos, gdef := f.layout("GSUB", false), f.layout("GPOS", true), ParseGDEF(f.tables["GDEF"])
	scripts, langs := ScriptTags(script), LanguageTags(lang)
	pb := NewPlanBuilder(gsub, gpos, gdef, scripts, langs)
	dir := LTR
	if rtl {
		dir = RTL
	}
	pb.SetZeroMarkAdvances(ZeroMarksLate)
	pb.SetCoords(f.coords)
	pb.SetContourPoints(f.points)
	pb.AddDefaultFeatures(dir)
	plan := pb.Build(user)

	// Marks join the cluster of the base they follow, then the text is
	// normalised for the font.
	hasMark := plan.GlobalMask()&maskOf(plan, "mark") != 0
	chars := make([]normChar, len(text))
	for i, r := range text {
		chars[i] = normChar{r, uint32(i)}
		if i > 0 && (isMark(r) || r == 0x200D) {
			chars[i].cluster = chars[i-1].cluster
		}
	}
	if u != nil {
		chars = normalize(u, f, chars, !hasMark)
	}
	for i, ch := range chars {
		r := ch.r
		if rtl {
			if m, ok := mirrors[r]; ok && f.cmap(m) != 0 {
				r = m
			}
		}
		b.Add(r, f.cmap(r), ch.cluster)
		var p uint32
		switch {
		case r == 0x200C:
			p = PropDefaultIgnorable | PropZWNJ
		case r == 0x200D:
			p = PropDefaultIgnorable | PropZWJ
		case isDefaultIgnorable(r):
			p = PropDefaultIgnorable
		}
		if isMark(r) {
			p |= PropMark
		}
		b.Props[i] = p
	}
	b.InitGlyphProps(gdef)
	b.SetMask(plan.GlobalMask())
	plan.ApplyGSUB(b)

	b.PreparePositions()
	for i := range b.ID {
		b.Ax[i] = f.advance(b.ID[i])
		if b.Props[i]&PropDefaultIgnorable != 0 {
			b.Ax[i] = 0 // before the lookups, so attachments do not count its width
		}
	}
	kernOff := false
	for _, ft := range user {
		if ft.Tag == TagOf("kern") {
			kernOff = ft.Value == 0
		}
	}
	plan.ApplyGPOS(b)
	if !kernOff && !HasFeature(gpos, TagOf("kern"), scripts, langs) {
		legacyKern(f, b)
	}
	b.ZeroMarkAdvances()

	space := f.cmap(' ')
	upem := int32(u16(f.tables["head"], 18))
	for i := range b.ID {
		if b.ID[i] != 0 || space == 0 {
			continue
		}
		// A Unicode space the font lacks becomes the space glyph at the width
		// the character calls for.
		if w, ok := spaceWidths[rune(b.Cp[i])]; ok {
			b.ID[i], b.Ax[i] = space, upem*w[0]/w[1]
		}
	}
	for i := range b.ID {
		if b.Props[i]&PropDefaultIgnorable != 0 {
			b.Ax[i], b.Ay[i] = 0, 0
			if space != 0 {
				b.ID[i] = space
			}
		}
	}
	if rtl {
		b.Reverse()
	}
	out := make([]outGlyph, b.Len())
	for i := range out {
		out[i] = outGlyph{b.ID[i], b.Cluster[i], b.Ax[i], b.Ay[i], b.Dx[i], b.Dy[i]}
	}
	return out
}

// legacyKern applies kern table format 0 pairs between neighbouring glyphs,
// splitting each value between the two.
func legacyKern(f *testFont, b *Buffer) {
	k := f.tables["kern"]
	if k == nil || u16(k, 0) != 0 {
		return
	}
	off := 4
	for range u16(k, 2) {
		ln, cov := u16(k, off+2), u16(k, off+4)
		if cov>>8 == 0 && cov&1 != 0 {
			n := u16(k, off+6)
			for i := 0; i+1 < b.Len(); i++ {
				if b.Props[i]&PropMark != 0 || b.Props[i+1]&PropMark != 0 {
					continue
				}
				key := uint32(b.ID[i])<<16 | b.ID[i+1]
				lo, hi := 0, n
				for lo < hi {
					m := (lo + hi) / 2
					p := uint32(u32(k, off+14+6*m))
					switch {
					case key < p:
						hi = m
					case key > p:
						lo = m + 1
					default:
						v := int32(i16(k, off+14+6*m+4))
						k1 := v >> 1
						k2 := v - k1
						b.Ax[i] += k1
						b.Ax[i+1] += k2
						b.Dx[i+1] += k2
						lo = hi
					}
				}
			}
		}
		off += ln
	}
}

func maskOf(p *Plan, tag string) uint32 {
	m, _, _ := p.FeatureMask(TagOf(tag))
	return m
}

// spaceWidths gives the width of a Unicode space as a fraction of the em.
var spaceWidths = map[rune][2]int32{
	0x2000: {1, 2}, 0x2001: {1, 1}, 0x2002: {1, 2}, 0x2003: {1, 1}, 0x2004: {1, 3}, 0x2005: {1, 4},
	0x2006: {1, 6}, 0x2009: {1, 5}, 0x200A: {1, 8}, 0x3000: {1, 1},
}
