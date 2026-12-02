package complexshape

import (
	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
	"recursiveai.org/go/onefont/internal/ucd"
)

// Glyph property bits the Universal Shaping Engine keeps between the basic
// feature stages and the reordering step. They sit above the bits the layout
// engine uses.
const (
	propReph    uint32 = 0x0800 // glyph made by rphf: moves after the base
	propPref    uint32 = 0x1000 // glyph made by pref: moves before the base
	propHalantX uint32 = 0x2000 // a halant that a feature replaced
)

// USE is the Universal Shaping Engine of Microsoft's "Creating and supporting
// OpenType fonts for the Universal Shaping Engine". It shapes the scripts
// that have no engine of their own: Balinese, Javanese, Tai Tham, Brahmi
// and the many others the document lists.
//
// The stages follow the document: split vowels are decomposed and broken
// clusters get a dotted circle (Prepare); clusters are found and numbered,
// and rphf is scoped to the first three glyphs of each (Setup); the basic
// features run in the document's groups with a pause after rphf and pref to
// learn which glyphs they made; reordering happens once after cjct; then the
// standard, and finally the positioning, features run over the whole run.
type USE struct {
	shaping.Default
	scratch
	permuter
	an shapeprep.USEAnalyzer

	rphfBit uint32
	pre     []int // pre-base glyphs of the cluster being reordered
	grp     []int // the same, in their final order
	rest    []int // the other glyphs, in order
	res     []int // the cluster's new order
}

// NewUSE returns the shaper for the Universal Shaping Engine scripts.
func NewUSE() shaping.Shaper { return &USE{} }

// Features adds the document's feature groups, in order.
func (u *USE) Features(pb *otlayout.PlanBuilder, c *shaping.Context) {
	tag := otlayout.TagOf
	// Marks lose their advance before positioning, and the dist feature adds
	// back the width of a mark glyph a font uses as a spacing sign (the
	// document's "Positional feature application" note on dist).
	pb.SetZeroMarkAdvances(otlayout.ZeroMarksEarly)
	pb.EnableFeature(tag("rvrn"))
	pb.AddPause(otlayout.GSUB, nil)
	if c.Dir == otlayout.RTL {
		pb.EnableFeature(tag("rtla"))
		pb.EnableFeature(tag("rtlm"))
	} else {
		pb.EnableFeature(tag("ltra"))
		pb.EnableFeature(tag("ltrm"))
	}
	// Default glyph pre-processing group.
	addFeatures(pb, c, otlayout.FeatureManualZWJ, "locl", "ccmp", "nukt", "akhn")
	pb.AddPause(otlayout.GSUB, u.pauseNote)
	// Reordering group: rphf then pref, each followed by a look at what it made.
	pb.AddFeature(tag("rphf"), otlayout.FeaturePerGlyph|otlayout.FeatureManualZWJ, 1)
	pb.AddPause(otlayout.GSUB, u.pauseReph)
	addFeatures(pb, c, otlayout.FeatureManualZWJ, "pref")
	pb.AddPause(otlayout.GSUB, u.pausePref)
	// Orthographic unit shaping group.
	addFeatures(pb, c, otlayout.FeatureManualZWJ, "rkrf", "abvf", "blwf", "half", "pstf", "vatu", "cjct")
	pb.AddPause(otlayout.GSUB, u.pauseReorder)
	// Standard typographic presentation, then positioning.
	addFeatures(pb, c, 0, "abvs", "blws", "calt", "clig", "haln", "liga", "pres", "psts", "rclt", "rlig",
		"curs", "dist", "kern", "mark", "abvm", "blwm", "mkmk")
}

// Prepare normalises, decomposes the split vowels (the document validates
// clusters on their parts) and inserts a dotted circle before every cluster
// that has no base.
func (u *USE) Prepare(c *shaping.Context, t *shaping.Text) {
	u.an.BelowFirst = belowFirst(c)
	u.Default.Prepare(c, t)
	u.splitVowels(c, t)
	_, sylls := u.an.Analyze(t.Runes)
	u.insertDottedCircles(c, t, sylls)
}

// splitVowels replaces every dependent vowel that has a canonical
// decomposition by its parts, recursively, when the face has glyphs for them.
func (u *USE) splitVowels(c *shaping.Context, t *shaping.Text) {
	need := false
	for _, r := range t.Runes {
		if r >= 0x80 && ucd.IndicSyllabicCategoryOf(r) == ucd.InSC_Vowel_Dependent {
			if _, _, ok := shapeprep.DecomposeOne(r); ok {
				need = true
				break
			}
		}
	}
	if !need {
		return
	}
	out, src := u.runes[:0], u.src[:0]
	var stack [8]rune
	for i, r := range t.Runes {
		stack[0] = r
		n := 1
		// The depth of a canonical decomposition chain is small; the stack
		// holds every part a character can have.
		for n > 0 {
			n--
			x := stack[n]
			if ucd.IndicSyllabicCategoryOf(x) == ucd.InSC_Vowel_Dependent && n+2 <= len(stack) {
				if a, b, ok := shapeprep.DecomposeOne(x); ok && c.Covers(a) && c.Covers(b) {
					stack[n], stack[n+1] = b, a
					n += 2
					continue
				}
			}
			out = append(out, x)
			src = append(src, t.Src[i])
		}
	}
	u.swap(t, out, src)
}

// belowFirst reports whether the run's script orders below-base vowels before
// above-base ones (see shapeprep.USEAnalyzer.BelowFirst).
func belowFirst(c *shaping.Context) bool {
	return c.Script == ucd.Script_Cakm || c.Script == ucd.Script_Cham
}

// Setup numbers the clusters and scopes rphf to the first three glyphs of
// each ("Reordering group": feature application is scoped to the first three
// glyphs in a cluster).
func (u *USE) Setup(c *shaping.Context, plan *otlayout.Plan, b *otlayout.Buffer) {
	u.an.BelowFirst = belowFirst(c)
	_, sylls := u.an.Analyze(u.glyphText(b))
	u.rphfBit = 0
	if mask, shift, ok := plan.FeatureMask(otlayout.TagOf("rphf")); ok {
		u.rphfBit = mask & (1 << shift)
	}
	for k, s := range sylls {
		for i := s.Start; i < s.End; i++ {
			b.Syllable[i] = syllableNumber(k)
		}
		if s.Kind == shapeprep.KindConsonant {
			for i := s.Start; i < min(s.End, s.Start+3); i++ {
				b.Mask[i] |= u.rphfBit
			}
		}
	}
}

// forSyllables calls f with each run of glyphs that share a cluster number.
func forSyllables(b *otlayout.Buffer, f func(s, e int)) {
	for s := 0; s < b.Len(); {
		e := s + 1
		for e < b.Len() && b.Syllable[e] == b.Syllable[s] {
			e++
		}
		f(s, e)
		s = e
	}
}

func useCat(b *otlayout.Buffer, i int) shapeprep.UseCat { return shapeprep.UseCategory(rune(b.Cp[i])) }

// pauseNote runs after a stage: a halant a feature replaced is no longer an
// explicit virama for the reordering step, and the substituted flag is
// cleared so the next stage's work can be told apart.
func (u *USE) pauseNote(b *otlayout.Buffer) {
	for i := range b.Props {
		if b.Props[i]&otlayout.PropSubstituted != 0 {
			if useCat(b, i) == shapeprep.UseH {
				b.Props[i] |= propHalantX
			}
			b.Props[i] &^= otlayout.PropSubstituted
		}
	}
}

// pauseReph marks the glyph rphf made in each cluster. Only the first three
// glyphs of a cluster were open to it.
func (u *USE) pauseReph(b *otlayout.Buffer) {
	if u.rphfBit != 0 {
		forSyllables(b, func(s, e int) {
			for i := s; i < min(e, s+3); i++ {
				if b.Props[i]&otlayout.PropSubstituted != 0 && b.Mask[i]&u.rphfBit != 0 {
					b.Props[i] |= propReph
					break
				}
			}
		})
	}
	u.pauseNote(b)
}

// pausePref marks the glyph pref made; the document reorders one per cluster.
func (u *USE) pausePref(b *otlayout.Buffer) {
	forSyllables(b, func(s, e int) {
		for i := s; i < e; i++ {
			if b.Props[i]&otlayout.PropSubstituted != 0 && b.Props[i]&propReph == 0 {
				b.Props[i] |= propPref
				break
			}
		}
	})
	u.pauseNote(b)
}

// pauseReorder is the document's "Glyph reordering": reph after the base,
// then the pre-base glyphs (VPre, VMPre and the pref glyph) before it, none
// of them moving past an explicit virama.
func (u *USE) pauseReorder(b *otlayout.Buffer) {
	u.pauseNote(b)
	forSyllables(b, func(s, e int) {
		if e-s > 1 {
			u.reorder(b, s, e)
		}
	})
}

// isTailCat reports whether a glyph of this class sits after the base part
// of a cluster: medials, vowels, modifiers and finals.
func isTailCat(c shapeprep.UseCat) bool {
	return c >= shapeprep.UseMPre && c <= shapeprep.UseFM
}

func (u *USE) reorder(b *otlayout.Buffer, s, e int) {
	// The first explicit virama bounds where reph goes; the last one bounds
	// where the pre-base glyphs go.
	firstV, lastV := -1, -1
	reph := -1
	u.pre = u.pre[:0]
	for i := s; i < e; i++ {
		c := useCat(b, i)
		switch {
		case c == shapeprep.UseH && b.Props[i]&(propHalantX|otlayout.PropSubstituted) == 0:
			if firstV < 0 {
				firstV = i
			}
			lastV = i
		case i == s && (b.Props[i]&propReph != 0 || c == shapeprep.UseR):
			reph = i
		}
		if i != reph && (c == shapeprep.UseVPre || c == shapeprep.UseVMPre || b.Props[i]&propPref != 0) {
			u.pre = append(u.pre, i)
		}
	}
	if reph < 0 && len(u.pre) == 0 {
		return
	}
	// Reph target: before the first explicit virama, or else before the
	// first glyph of the tail, or else the cluster end.
	rt := e
	if reph >= 0 {
		for i := s + 1; i < e; i++ {
			if i == firstV || isTailCat(useCat(b, i)) {
				rt = i
				break
			}
		}
	}
	// Each pre-base glyph goes to the front in logical order, the pref glyph
	// first, then the vowels, then the vowel modifiers, so the result reads
	// VMPre, VPre, pref, and glyphs of one kind end up in reverse of their
	// logical order.
	u.grp = u.grp[:0]
	for kind := range 3 {
		for k := len(u.pre) - 1; k >= 0; k-- {
			c := useCat(b, u.pre[k])
			if (kind == 0 && c == shapeprep.UseVMPre) || (kind == 1 && c == shapeprep.UseVPre) ||
				(kind == 2 && c != shapeprep.UseVMPre && c != shapeprep.UseVPre) {
				u.grp = append(u.grp, u.pre[k])
			}
		}
	}
	// The rest, in order, and the place of the first spacing glyph after
	// the last explicit virama.
	u.rest = u.rest[:0]
	pi := 0 // u.pre is ascending: walk it alongside
	for i := s; i < e; i++ {
		if i == reph {
			continue
		}
		if pi < len(u.pre) && u.pre[pi] == i {
			pi++
			continue
		}
		u.rest = append(u.rest, i)
	}
	from := s
	if lastV >= 0 {
		from = lastV + 1
	}
	at := len(u.rest)
	for k, i := range u.rest {
		if i >= from && b.Props[i]&otlayout.PropMark == 0 && !isTailCat(useCat(b, i)) {
			at = k
			break
		}
	}
	u.res = append(u.res[:0], u.rest[:at]...)
	u.res = append(u.res, u.grp...)
	u.res = append(u.res, u.rest[at:]...)
	if reph >= 0 {
		// Insert the reph before the glyph that was at rt.
		pos := len(u.res)
		if rt < e {
			for k, i := range u.res {
				if i == rt {
					pos = k
					break
				}
			}
		}
		u.res = append(u.res, 0)
		copy(u.res[pos+1:], u.res[pos:])
		u.res[pos] = reph
	}
	if u.permuter.apply(b, s, u.res) && reph >= 0 {
		// A moved reph ties the whole cluster to one cluster value, as in
		// HarfBuzz's level 0 output.
		b.MergeClusters(s, e)
	}
}

// Behavior stops the engine from zeroing mark advances after positioning:
// the plan zeroed them before, and dist may have restored some.
func (u *USE) Behavior() shaping.Behavior { return shaping.KeepMarkAdvances }

// Finish keeps a joiner glyph a lookup produced: a font may turn a ZWJ into a
// visible form, and only a joiner left as it was is hidden by the engine.
func (u *USE) Finish(c *shaping.Context, b *otlayout.Buffer) {
	for i, p := range b.Props {
		if p&otlayout.PropDefaultIgnorable != 0 && p&(otlayout.PropSubstituted|otlayout.PropLigated) != 0 {
			b.Props[i] &^= otlayout.PropDefaultIgnorable
		}
	}
}
