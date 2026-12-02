package onefont

import (
	"errors"
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// multiplyFont replaces glyph 1 ("A") by copies copies of itself.
func multiplyFont(t testing.TB, copies int) *Face {
	coverage := be16(1, 1, 1)
	seq := be16(copies)
	for range copies {
		seq = append(seq, be16(1)...)
	}
	sub := join(be16(1, 8, 1, 8+len(coverage)), coverage, seq)
	data := withTables(t, fonttest.TrueType(),
		fonttest.Table{Tag: "GSUB", Data: layoutBlob("ccmp", 2, sub)})
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A run may grow to four times its length: a font that triples every glyph
// shapes completely, one that makes eight copies gets ErrLimit and an empty
// run, and the result depends on counts only.
func TestShapeGrowthLimit(t *testing.T) {
	text := strings.Repeat("A", 10000)
	r, err := Shape(text, multiplyFont(t, 3))
	if err != nil || r.Len() != 30000 {
		t.Fatalf("3 copies: %d glyphs, %v", r.Len(), err)
	}
	r, err = Shape(text, multiplyFont(t, 8))
	if !errors.Is(err, ErrLimit) || r != nil {
		t.Fatalf("8 copies: %v, %v", r, err)
	}
	// Reused shaper and run: the failure leaves the run empty and the shaper usable.
	var s Shaper
	var run Run
	if err := s.Shape(&run, text, multiplyFont(t, 8)); !errors.Is(err, ErrLimit) || run.Len() != 0 {
		t.Fatalf("reused: %d glyphs, %v", run.Len(), err)
	}
	if err := s.Shape(&run, text, multiplyFont(t, 2)); err != nil || run.Len() != 20000 {
		t.Fatalf("after the limit: %d glyphs, %v", run.Len(), err)
	}
}

// A long text that needs no growth shapes completely: the limit constrains
// lookups that multiply glyphs, not the length of the text.
func TestShapeLongText(t *testing.T) {
	if testing.Short() {
		t.Skip("one megabyte of text")
	}
	f, err := Parse(fonttest.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	r, err := Shape(strings.Repeat("ABAB", 1<<18), f)
	if err != nil || r.Len() != 1<<20 {
		t.Fatalf("%d glyphs, %v", r.Len(), err)
	}
}
