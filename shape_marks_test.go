package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// A Hebrew point the font has no glyph for is a combining mark by its
// character, though glyph 0 is in no GDEF class: it must not take the
// notdef box's advance beside its letter.
func TestHebrewMissingMarkHasNoAdvance(t *testing.T) {
	// GDEF with a glyph class definition that classes glyph 1 as a base.
	gdef := join(be16(1, 0, 12, 0, 0, 0), be16(1, 1, 1, 1))
	data := withTables(t, fonttest.TrueType(), fonttest.Table{Tag: "GDEF", Data: gdef})
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	r := shapeString(t, f, "\u05d0\u05b0\u05bd", WithScript("Hebr"))
	notdef := f.Advance(0)
	if notdef == 0 {
		t.Fatal("the test font's notdef has no advance")
	}
	var total int32
	for i, g := range r.Glyphs {
		total += r.AdvanceX[i]
		if g != 0 {
			t.Errorf("glyph %d is %d, want notdef", i, g)
		}
	}
	if total != notdef {
		t.Errorf("total advance %d, want one letter's %d (marks 0): %v", total, notdef, r.AdvanceX)
	}
	// Latin shaping of the same characters keeps the font's say: glyph 0 has
	// no class there, so the box stays.
	l := shapeString(t, f, "A\u05b0", WithScript("Latn"))
	if l.AdvanceX[len(l.AdvanceX)-1] == 0 && l.Glyphs[len(l.Glyphs)-1] == 0 {
		t.Errorf("a missing mark in Latin text has no advance: %v", l.AdvanceX)
	}
}

// With no space glyph to stand in for them, default-ignorable characters
// leave no glyph in the run.
func TestIgnorablesWithoutSpaceGlyphAreDropped(t *testing.T) {
	f, err := Parse(fonttest.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	if f.GlyphIndex(' ') != 0 {
		t.Skip("the test font has a space glyph")
	}
	r := shapeString(t, f, "A\ufe0f\u00adB\u200b", WithOrigins())
	if want := []GlyphID{1, 2}; !reflect.DeepEqual(r.Glyphs, want) {
		t.Errorf("glyphs %v, want %v", r.Glyphs, want)
	}
	if len(r.Clusters) != 2 || len(r.AdvanceX) != 2 || len(r.OffsetY) != 2 || len(r.Origins) != 2 {
		t.Errorf("slices out of step: %d %d %d %d", len(r.Clusters), len(r.AdvanceX), len(r.OffsetY), len(r.Origins))
	}
}
