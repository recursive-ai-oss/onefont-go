package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// anchorRec is an anchor table, format 1.
func anchorRec(x, y int) []byte { return be16(1, x, y) }

// cursiveSub is a cursive attachment subtable (GPOS lookup type 3) over one
// glyph that has both an entry anchor and an exit anchor.
func cursiveSub(gid, ex, ey, xx, xy int) []byte {
	cov := cov1(gid)
	// Header 6 bytes, one record of two offsets, then coverage and anchors.
	covOff := 10
	entry := covOff + len(cov)
	exit := entry + 6
	return join(be16(1, covOff, 1, entry, exit), cov, anchorRec(ex, ey), anchorRec(xx, xy))
}

// layoutFont maps chars to glyphs 1..n, in order, with the given tables.
func layoutFont(t testing.TB, chars []rune, tables ...fonttest.Table) *Face {
	return joiningFont(t, chars, tables...)
}

// The dist feature positions adjacent glyphs by distance (OpenType feature
// registry); Nastaliq fonts use it for word and space adjustments. It must
// run in every horizontal script, not only in the Indic and Universal
// Shaping Engine shapers.
func TestDistanceFeatureRunsInEveryHorizontalScript(t *testing.T) {
	// Glyph 2 gets 70 extra units of advance from dist, where it is in a
	// font with GPOS; glyph 1 is a space.
	single := join(be16(1, 8, 0x0004, 70), cov1(2))
	gpos := layoutTable(true, []testFeature{{"dist", []int{0}}}, []testLookup{{1, 0, [][]byte{single}, false}})
	plain := layoutFont(t, []rune{' ', 0x0628, 0x0e01, 'A'})
	with := layoutFont(t, []rune{' ', 0x0628, 0x0e01, 'A'}, fonttest.Table{Tag: "GPOS", Data: gpos})
	// Glyph 2 is U+0628 in all three texts below: the characters differ in
	// script only through the script option, so the same glyph is shaped as
	// Arabic, Thai and Latin text.
	for _, script := range []string{"Arab", "Thai", "Latn"} {
		a := shapeString(t, plain, "\u0628", WithScript(script))
		b := shapeString(t, with, "\u0628", WithScript(script))
		if got, want := b.AdvanceX[0]-a.AdvanceX[0], int32(70); got != want {
			t.Errorf("%s: dist added %d units of advance, want %d", script, got, want)
		}
	}
	// Turning the feature off removes the adjustment.
	off, _ := ParseFeature("-dist")
	r := shapeString(t, with, "\u0628", WithScript("Arab"), WithFeatures(off))
	if r.AdvanceX[0] != shapeString(t, plain, "\u0628", WithScript("Arab")).AdvanceX[0] {
		t.Errorf("-dist still adjusted the advance: %v", r.AdvanceX)
	}
}

// In right-to-left text a cursive connection's shift goes on the glyph that
// leaves it: the later glyph's advance is its entry anchor and the earlier
// glyph moves left by its exit anchor. In a chain of three the middle glyph is
// both, so its advance is the entry anchor less the exit anchor.
func TestCursiveChainRightToLeft(t *testing.T) {
	gpos := layoutTable(true, []testFeature{{"curs", []int{0}}},
		[]testLookup{{3, 0, [][]byte{cursiveSub(2, 30, 20, 400, 50)}, false}})
	f := layoutFont(t, []rune{' ', 0x0628}, fonttest.Table{Tag: "GPOS", Data: gpos})
	r := shapeString(t, f, "\u0628\u0628\u0628")
	adv := f.Advance(2)
	// The run is in visual order, so the last character comes first.
	if want := []int32{30, 30 - 400, adv - 400}; !reflect.DeepEqual(r.AdvanceX, want) {
		t.Errorf("advances %v, want %v", r.AdvanceX, want)
	}
	if want := []int32{0, -400, -400}; !reflect.DeepEqual(r.OffsetX, want) {
		t.Errorf("offsets %v, want %v", r.OffsetX, want)
	}
}

// A combining mark in a font with no GDEF glyph classes takes no advance after
// positioning, as one the font's GDEF classes as a mark does.
func TestMarkWithoutGlyphClassesHasNoAdvance(t *testing.T) {
	f := layoutFont(t, []rune{0x0628, 0x0670})
	if f.Advance(f.GlyphIndex(0x0670)) == 0 {
		t.Fatal("the font gives U+0670 no advance of its own")
	}
	for _, text := range []string{"\u0628\u0670", "\u0670\u0628"} {
		r := shapeString(t, f, text)
		var mark int32 = -1
		for i, g := range r.Glyphs {
			if g == f.GlyphIndex(0x0670) {
				mark = r.AdvanceX[i]
			}
		}
		if mark != 0 {
			t.Errorf("U+0670 kept advance %d: %v", mark, r.AdvanceX)
		}
	}
}
