package complexshape

import (
	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
)

// Khmer is the shaper for Khmer script, following Microsoft's "Developing
// OpenType Fonts for Khmer Script".
//
// Prepare splits the vowels that have a part before the base into that part
// (U+17C1) and the vowel itself, which the font's abvf or pstf lookup turns
// into the second half, and adds dotted circles ("Invalid combining marks").
// Setup tags the glyphs each basic feature is for: pref for a COENG RO pair
// (subscript type 2), blwf for the other type 1 subscripts and for a register
// shifter before an above vowel, pstf for type 3 subscripts and for the
// second half of a post-base split vowel, abvf for the second half of the
// above-base split vowel. After locl and ccmp a pause moves COENG RO and the
// pre-base vowels to the front of the syllable; then pref, blwf, abvf and
// pstf run one after the other, then the presentation features, then the
// positioning ones.
type Khmer struct {
	shaping.Default
	scratch
	permuter
	an   shapeprep.KhmerAnalyzer
	res  []int
	bits struct{ pref, blwf, abvf, pstf uint32 }
}

// NewKhmer returns the Khmer shaper.
func NewKhmer() shaping.Shaper { return &Khmer{} }

// Features adds the Khmer feature order.
func (k *Khmer) Features(pb *otlayout.PlanBuilder, c *shaping.Context) {
	tag := otlayout.TagOf
	pb.EnableFeature(tag("locl"))
	pb.EnableFeature(tag("ccmp"))
	pb.AddPause(otlayout.GSUB, k.pauseReorder)
	for _, f := range [...]string{"pref", "blwf", "abvf", "pstf", "cfar"} {
		pb.AddFeature(tag(f), otlayout.FeaturePerGlyph, 1)
		pb.AddPause(otlayout.GSUB, nil)
	}
	for _, f := range [...]string{"pres", "abvs", "blws", "psts", "clig", "calt", "rclt", "liga", "rlig",
		"curs", "dist", "kern", "abvm", "blwm", "mark", "mkmk"} {
		pb.EnableFeature(tag(f))
	}
}

// khmerSplit returns the parts of a Khmer vowel written in two pieces, the
// pre-base piece (U+17C1) first. The second part is the vowel itself, so its
// glyph is the one a font's abvf or pstf lookup replaces.
func khmerSplit(r rune) (rune, bool) {
	switch r {
	case 0x17BE, 0x17BF, 0x17C0, 0x17C4, 0x17C5:
		return 0x17C1, true
	}
	return 0, false
}

// Prepare normalises, splits the two-piece vowels and adds dotted circles.
func (k *Khmer) Prepare(c *shaping.Context, t *shaping.Text) {
	k.Default.Prepare(c, t)
	has := false
	for _, r := range t.Runes {
		if _, ok := khmerSplit(r); ok {
			has = true
			break
		}
	}
	if has && c.Covers(0x17C1) {
		out, src := k.runes[:0], k.src[:0]
		for i, r := range t.Runes {
			if first, ok := khmerSplit(r); ok {
				out = append(out, first)
				src = append(src, t.Src[i])
			}
			out = append(out, r)
			src = append(src, t.Src[i])
		}
		k.swap(t, out, src)
	}
	_, _, sylls := k.an.Analyze(t.Runes)
	k.insertDottedCircles(c, t, sylls)
}

// khmerPostSubscript reports whether the subscript form of r is a type 3
// subscript, the ones that carry an arm to the right of the base.
func khmerPostSubscript(r rune) bool {
	switch r {
	case 0x1783, 0x1788, 0x178D, 0x1794, 0x1799, 0x179E, 0x179F, 0x17A1:
		return true
	}
	return false
}

// Setup numbers the syllables and sets the per-glyph feature masks.
func (k *Khmer) Setup(c *shaping.Context, plan *otlayout.Plan, b *otlayout.Buffer) {
	bit := func(tag string) uint32 {
		m, s, ok := plan.FeatureMask(otlayout.TagOf(tag))
		if !ok {
			return 0
		}
		return m & (1 << s)
	}
	k.bits.pref, k.bits.blwf, k.bits.abvf, k.bits.pstf = bit("pref"), bit("blwf"), bit("abvf"), bit("pstf")
	text := k.glyphText(b)
	cats, _, sylls := k.an.Analyze(text)
	for n, y := range sylls {
		for i := y.Start; i < y.End; i++ {
			b.Syllable[i] = syllableNumber(n)
		}
		if y.Kind == shapeprep.KindNonCluster {
			continue
		}
		for i := y.Start; i < y.End; i++ {
			r := text[i]
			switch {
			case cats[i] == shapeprep.KhmerCoeng && i+1 < y.End:
				nx := text[i+1]
				switch {
				case nx == 0x179A:
					b.Mask[i] |= k.bits.pref
					b.Mask[i+1] |= k.bits.pref
				case khmerPostSubscript(nx):
					b.Mask[i] |= k.bits.pstf
					b.Mask[i+1] |= k.bits.pstf
				default:
					b.Mask[i] |= k.bits.blwf
					b.Mask[i+1] |= k.bits.blwf
				}
			case cats[i] == shapeprep.KhmerShifter && i+1 < y.End && cats[i+1] == shapeprep.KhmerAboveV:
				b.Mask[i] |= k.bits.blwf
			case r == 0x17BE && i > y.Start && text[i-1] == 0x17C1:
				b.Mask[i] |= k.bits.abvf
			case (r == 0x17BF || r == 0x17C0 || r == 0x17C4 || r == 0x17C5) && i > y.Start && text[i-1] == 0x17C1:
				b.Mask[i] |= k.bits.pstf
			}
		}
	}
}

// pauseReorder moves, in every syllable, the COENG RO pair to just before the
// base and then the pre-base vowels to the very front.
func (k *Khmer) pauseReorder(b *otlayout.Buffer) {
	forSyllables(b, func(s, e int) {
		if e-s < 2 {
			return
		}
		cat := func(i int) shapeprep.KhmerCat {
			c, _ := shapeprep.KhmerCategory(rune(b.Cp[i]))
			return c
		}
		// Only syllables that start with a base reorder.
		switch cat(s) {
		case shapeprep.KhmerConsonant, shapeprep.KhmerRo, shapeprep.KhmerIndVowel, shapeprep.KhmerNumber, shapeprep.KhmerPlaceholder:
		default:
			return
		}
		coengRo := -1
		for i := s + 1; i+1 < e; i++ {
			if cat(i) == shapeprep.KhmerCoeng && rune(b.Cp[i+1]) == 0x179A {
				coengRo = i
				break
			}
		}
		k.res = k.res[:0]
		for i := s; i < e; i++ {
			if cat(i) == shapeprep.KhmerPreV {
				k.res = append(k.res, i)
			}
		}
		if coengRo >= 0 || len(k.res) > 0 {
			if coengRo >= 0 {
				k.res = append(k.res, coengRo, coengRo+1)
			}
			for i := s; i < e; i++ {
				if cat(i) != shapeprep.KhmerPreV && (coengRo < 0 || (i != coengRo && i != coengRo+1)) {
					k.res = append(k.res, i)
				}
			}
			k.permuter.apply(b, s, k.res)
		}
		// HarfBuzz keeps a Khmer syllable in one cluster.
		b.MergeClusters(s, e)
	})
}
