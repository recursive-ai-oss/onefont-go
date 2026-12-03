package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// boxGlyph returns a simple TrueType glyph whose header box is the given one.
func boxGlyph(x0, y0, x1, y1 int) []byte {
	g := fonttest.Raw.SimpleGlyph([]int{3}, []fonttest.GlyphPoint{{X: x0, Y: y0, On: true}, {X: x1, Y: y0, On: true}, {X: x1, Y: y1, On: true}, {X: x0, Y: y1, On: true}})
	for i, v := range []int{x0, y0, x1, y1} {
		g[2+2*i], g[3+2*i] = byte(uint16(int16(v))>>8), byte(uint16(int16(v)))
	}
	return g
}

// markFont has no GPOS table. Glyph 1 (the letter x, advance 600) has the box
// 50,0 to 550,500; glyph 2 (U+0301, an above mark) and glyph 3 (U+0323, a
// below mark) have boxes of their own; glyph 4 is U+0903, a spacing mark.
func markFont(t *testing.T, chars ...rune) *Face {
	t.Helper()
	glyphs := [][]byte{nil, boxGlyph(50, 0, 550, 500), boxGlyph(-20, 550, 120, 700), boxGlyph(0, -200, 100, -120), boxGlyph(0, 0, 100, 100)}
	data := fonttest.Custom(glyphs, fonttest.CmapSub{Plat: 3, Enc: 10, Data: cmap12Of(chars...)})
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Without a GPOS table the marks are placed from the glyph boxes: centred on
// the base's advance, above with a gap of 1/16 em, below under the base. The
// numbers are what hb-shape prints for the same boxes.
func TestMarksPlacedFromBoxesWithoutGPOS(t *testing.T) {
	f := markFont(t, 'x', 0x301, 0x323, 0x903)
	r := shapeString(t, f, "x\u0323\u0301", WithScript("Latn"), WithDirection(DirectionLTR))
	// Canonical order puts the below mark first. The above mark: x = (600-140)/2+20 = 250 from the base's origin, so
	// -350 from the pen after the base; y = 500-550+62 = 12.
	// The below mark: x = (600-100)/2 = 250; y = 0+120-62 = 58, which would
	// lift it, so it stays at 0.
	if want := []GlyphID{1, 3, 2}; !reflect.DeepEqual(r.Glyphs, want) {
		t.Fatalf("glyphs %v, want %v", r.Glyphs, want)
	}
	if want := []int32{600, 0, 0}; !reflect.DeepEqual(r.AdvanceX, want) {
		t.Errorf("advances %v, want %v", r.AdvanceX, want)
	}
	if want := []int32{0, -350, -350}; !reflect.DeepEqual(r.OffsetX, want) {
		t.Errorf("x offsets %v, want %v", r.OffsetX, want)
	}
	if want := []int32{0, 0, 12}; !reflect.DeepEqual(r.OffsetY, want) {
		t.Errorf("y offsets %v, want %v", r.OffsetY, want)
	}
	// A second mark of the same kind rises over the first: the first now
	// reaches 712, so y = 712-550+62 = 224.
	r = shapeString(t, f, "x\u0301\u0301", WithScript("Latn"), WithDirection(DirectionLTR))
	if want := []int32{0, 12, 224}; !reflect.DeepEqual(r.OffsetY, want) {
		t.Errorf("stacked y offsets %v, want %v", r.OffsetY, want)
	}
	// The same letters in a right-to-left run: the mark stands before the base
	// in display order, so offsets are from the base's left edge.
	rtl := shapeString(t, f, "x\u0301", WithScript("Arab"), WithDirection(DirectionRTL))
	if want := []GlyphID{2, 1}; !reflect.DeepEqual(rtl.Glyphs, want) {
		t.Fatalf("rtl glyphs %v, want %v", rtl.Glyphs, want)
	}
	if rtl.OffsetX[0] != 250 || rtl.OffsetY[0] != 12 {
		t.Errorf("rtl mark offset %d,%d, want 250,12", rtl.OffsetX[0], rtl.OffsetY[0])
	}
}

// A spacing mark (Mc) keeps its advance in a face without glyph classes,
// where only nonspacing marks lose theirs, and it is not moved.
func TestSpacingMarkKeepsAdvance(t *testing.T) {
	f := markFont(t, 'x', 0x301, 0x323, 0x903)
	r := shapeString(t, f, "x\u0903", WithScript("Latn"), WithDirection(DirectionLTR))
	if want := []int32{600, f.Advance(4)}; !reflect.DeepEqual(r.AdvanceX, want) || f.Advance(4) == 0 {
		t.Errorf("advances %v, want %v", r.AdvanceX, want)
	}
	if r.OffsetX[1] != 0 || r.OffsetY[1] != 0 {
		t.Errorf("spacing mark offset %d,%d, want 0,0", r.OffsetX[1], r.OffsetY[1])
	}
}

// The deprecated combining marks U+0340 to U+0344 are the plain marks, so a
// face that maps both shapes the plain one.
func TestDeprecatedCombiningMarkUsesPlainMark(t *testing.T) {
	f := markFont(t, 'x', 0x300, 0x340)
	r := shapeString(t, f, "x\u0340", WithScript("Latn"), WithDirection(DirectionLTR))
	if want := []GlyphID{1, 2}; !reflect.DeepEqual(r.Glyphs, want) {
		t.Errorf("glyphs %v, want %v (U+0300's glyph)", r.Glyphs, want)
	}
}

// A run of only tatweels (U+0640, Common by script) is Arabic text: the
// tatweels join each other, as the run's neighbours would make them.
func TestTatweelRunJoins(t *testing.T) {
	// Tatweel is glyph 2 (the space is glyph 1).
	tags := []string{"isol", "fina", "medi", "init"}
	gsub := multiLayout(tags, []int{2, 2, 2, 2}, []int{11, 12, 13, 14})
	f := joiningFont(t, []rune{' ', 0x0640}, fonttest.Table{Tag: "GSUB", Data: gsub})
	for _, tc := range []struct {
		text string
		want []GlyphID // visual order
	}{
		{"\u0640", []GlyphID{11}},
		{"\u0640\u0640", []GlyphID{12, 14}},
		{"\u0640\u0640\u0640", []GlyphID{12, 13, 14}},
	} {
		r := shapeString(t, f, tc.text, WithDirection(DirectionRTL))
		if !reflect.DeepEqual(r.Glyphs, tc.want) {
			t.Errorf("%q: glyphs %v, want %v", tc.text, r.Glyphs, tc.want)
		}
		if r.Script != "Arab" {
			t.Errorf("%q: script %q, want Arab", tc.text, r.Script)
		}
	}
	// Digits and spaces alone stay without a script.
	if r := shapeString(t, f, "1 2"); r.Script != "Zyyy" {
		t.Errorf("script of digits %q, want Zyyy", r.Script)
	}
}
