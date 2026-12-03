package shaping

import (
	"slices"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/ucd"
)

// Default shapes every script that has no shaper of its own: Latin, Greek,
// Cyrillic, CJK and the rest. It applies the horizontal feature set of
// Microsoft's "standard scripts" development page and leaves positioning of
// marks to the font's mark and mkmk features.
type Default struct {
	Base
	norm       shapeprep.Normalizer
	runes      []rune
	src        []int32
	hebrewMode bool
}

// NewDefault returns the default shaper.
func NewDefault() Shaper { return &Default{} }

// Features adds the default horizontal feature set.
func (d *Default) Features(pb *otlayout.PlanBuilder, c *Context) { pb.AddDefaultFeatures(c.Dir) }

// Prepare normalises the run for the face: characters the face cannot show
// whole are decomposed, marks are put in canonical order, and pairs the face
// has a composed glyph for are composed again.
func (d *Default) Prepare(c *Context, t *Text) {
	d.norm = shapeprep.Normalizer{Covers: c.Covers, Mode: shapeprep.NormCompose, Hebrew: d.hebrewMode, NoHangulCompose: true}
	d.normalize(t)
}

// normalize replaces t by its normalised form with source indices composed
// through t.Src.
func (d *Default) normalize(t *Text) {
	var idx []int32
	if d.src == nil {
		d.src = make([]int32, 0, len(t.Runes))
	}
	d.runes, idx = d.norm.Normalize(d.runes[:0], d.src[:0], t.Runes)
	for i, k := range idx {
		idx[i] = t.Src[k]
	}
	t.Runes, d.runes = d.runes, t.Runes
	t.Src, d.src = idx, t.Src
}

// Hebrew is the shaper for Hebrew script. It is the default shaper plus the
// Hebrew point order and, for faces without a GPOS mark feature, the Hebrew
// presentation forms.
type Hebrew struct{ Default }

// NewHebrew returns the Hebrew shaper.
func NewHebrew() Shaper { return &Hebrew{} }

// Finish zeroes the advance of a combining mark the face has no glyph for,
// when the face has no GPOS mark feature for Hebrew. Glyph 0 is in no GDEF
// class, so the engine's class-based zeroing misses it, and a Hebrew point
// would otherwise take a full-width notdef box beside its letter.
func (h *Hebrew) Finish(c *Context, b *otlayout.Buffer) {
	if !h.hebrewMode {
		return
	}
	for i, id := range b.ID {
		if id == 0 && i < len(b.Ax) && IsMark(rune(b.Cp[i])) {
			b.Ax[i] = 0
		}
	}
}

// Prepare normalises, composes presentation forms when the face cannot place
// marks itself, and orders the Hebrew points.
func (h *Hebrew) Prepare(c *Context, t *Text) {
	h.hebrewMode = !otlayout.HasFeature(c.GPOS, otlayout.TagOf("mark"), c.ScriptTags, c.LangTags) || featureOff(c, "mark")
	h.Default.Prepare(c, t)
	orderHebrewMarks(t)
}

// hebrewRank is the sort key of a Hebrew point within a run of marks after
// one base. The Unicode canonical combining classes of the points (UCD
// UnicodeData, classes 10 to 26) put the vowels before the dagesh and the
// shin and sin dots after it, which is not the order a font's mark
// positioning expects. Microsoft's Hebrew script development page describes
// the stacking a base takes: first the consonant markers (shin or sin dot,
// dagesh), then the vowel sign, then cantillation. The key follows that:
//
//	shin dot, sin dot, dagesh, rafe, vowel points in combining class order,
//	meteg, point varika, then every other mark by its class.
//
// The relative order of two marks of the same kind is not changed.
func hebrewRank(r rune) int {
	cc := int(shapeprep.CombiningClass(r))
	switch {
	case cc == 24: // shin dot
		return 0
	case cc == 25: // sin dot
		return 1
	case cc == 21: // dagesh or mapiq
		return 2
	case cc == 23: // rafe
		return 3
	case cc >= 10 && cc <= 20: // sheva, hataf vowels, hiriq, tsere, segol, patah, qamats, holam, qubuts
		return 4 + cc - 10
	case cc == 22: // meteg
		return 15
	case cc == 26: // point varika
		return 16
	}
	return 100 + cc
}

// orderHebrewMarks sorts each run of marks in t by hebrewRank. Only runs
// that hold a Hebrew point are touched.
func orderHebrewMarks(t *Text) {
	r := t.Runes
	for i := 0; i < len(r); {
		if shapeprep.CombiningClass(r[i]) == 0 {
			i++
			continue
		}
		j := i + 1
		for j < len(r) && shapeprep.CombiningClass(r[j]) != 0 {
			j++
		}
		hebrew := false
		for _, m := range r[i:j] {
			if cc := shapeprep.CombiningClass(m); cc >= 10 && cc <= 26 {
				hebrew = true
				break
			}
		}
		if hebrew && j-i > 1 {
			sortMarks(r[i:j], t.Src[i:j])
		}
		i = j
	}
}

type markEntry struct {
	r    rune
	src  int32
	rank int
}

func sortMarks(r []rune, src []int32) {
	// Runs of marks are short; a stack array covers every real one.
	var small [16]markEntry
	es := small[:0]
	for i := range r {
		es = append(es, markEntry{r[i], src[i], hebrewRank(r[i])})
	}
	slices.SortStableFunc(es, func(a, b markEntry) int { return a.rank - b.rank })
	for i, e := range es {
		r[i], src[i] = e.r, e.src
	}
}

// IsDefaultIgnorable reports whether r is hidden as a default-ignorable
// character. It is the Default_Ignorable_Code_Point property
// (DerivedCoreProperties.txt, Unicode 17.0.0, sha256
// 24c7fed1195c482faaefd5c1e7eb821c5ee1fb6de07ecdbaa64b56a99da22c08) without
// the Hangul fillers (U+115F, U+1160, U+3164, U+FFA0), which take up room
// and are shown.
func IsDefaultIgnorable(r rune) bool {
	// Ranges, sorted: the list is short, so a binary search is enough.
	lo, hi := 0, len(defaultIgnorable)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		switch e := defaultIgnorable[m]; {
		case r < e[0]:
			hi = m
		case r > e[1]:
			lo = m + 1
		default:
			return true
		}
	}
	return false
}

var defaultIgnorable = [...][2]rune{
	{0x00AD, 0x00AD}, {0x034F, 0x034F}, {0x061C, 0x061C}, {0x17B4, 0x17B5},
	{0x180B, 0x180F}, {0x200B, 0x200F}, {0x202A, 0x202E}, {0x2060, 0x206F},
	{0xFE00, 0xFE0F}, {0xFEFF, 0xFEFF}, {0xFFF0, 0xFFF8}, {0x1BCA0, 0x1BCA3},
	{0x1D173, 0x1D17A}, {0xE0000, 0xE0FFF},
}

// IsMark reports whether r is a nonspacing, spacing or enclosing mark.
func IsMark(r rune) bool {
	switch ucd.GeneralCategoryOf(r) {
	case ucd.GC_Mn, ucd.GC_Mc, ucd.GC_Me:
		return true
	}
	return false
}

// featureOff reports whether the caller turned the feature off.
func featureOff(c *Context, tag string) bool {
	off := false
	for _, f := range c.Features {
		if f.Tag == otlayout.TagOf(tag) {
			off = f.Value == 0
		}
	}
	return off
}
