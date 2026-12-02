package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// cmap12 returns a format 12 cmap subtable mapping each character to the
// glyph with the same position in glyphs of chars (glyph 1 for chars[0]).
func cmap12Of(chars ...rune) []byte {
	b := be16(12, 0)
	b = append(b, 0, 0, 0, 0) // length, patched below
	b = append(b, 0, 0, 0, 0) // language
	b = append(b, 0, 0, 0, byte(len(chars)))
	for i, c := range chars {
		b = append(b, byte(c>>24), byte(c>>16), byte(c>>8), byte(c))
		b = append(b, byte(c>>24), byte(c>>16), byte(c>>8), byte(c))
		b = append(b, 0, 0, 0, byte(i+1))
	}
	n := len(b)
	b[4], b[5], b[6], b[7] = byte(n>>24), byte(n>>16), byte(n>>8), byte(n)
	return b
}

// multiLayout builds a GSUB table with one DFLT script whose default
// language system lists every feature; feature i has one lookup i, a
// single substitution (format 2) of from[i] to to[i], over all given
// glyphs.
func multiLayout(tags []string, from, to []int) []byte {
	n := len(tags)
	var lookups [][]byte
	for i := range n {
		cov := be16(1, 1, from[i])
		// SingleSubst format 2: coverage offset, glyph count, substitutes.
		sub := join(be16(2, 8, 1, to[i]), cov)
		lookups = append(lookups, join(be16(1, 0, 1, 8), sub))
	}
	langSys := be16(0, 0xFFFF, n)
	for i := range n {
		langSys = join(langSys, be16(i))
	}
	script := join(be16(4, 0), langSys)
	scriptList := join(be16(1), []byte("DFLT"), be16(8), script)
	featureList := be16(n)
	var feats []byte
	off := 2 + 6*n
	for i, t := range tags {
		featureList = join(featureList, []byte(t), be16(off+len(feats)))
		feats = join(feats, be16(0, 1, i))
	}
	featureList = join(featureList, feats)
	lookupList := be16(n)
	off = 2 + 2*n
	var body []byte
	for _, l := range lookups {
		lookupList = join(lookupList, be16(off+len(body)))
		body = join(body, l)
	}
	lookupList = join(lookupList, body)
	hdr := 10
	return join(be16(1, 0, hdr, hdr+len(scriptList), hdr+len(scriptList)+len(featureList)),
		scriptList, featureList, lookupList)
}

// joiningFont maps beh (dual joining), alef (right joining) and a
// non-joining letter, and substitutes a distinct glyph for each form of beh.
func joiningFont(t testing.TB, chars []rune, extra ...fonttest.Table) *Face {
	glyphs := make([][]byte, len(chars)+1)
	data := fonttest.Custom(glyphs, fonttest.CmapSub{Plat: 3, Enc: 10, Data: cmap12Of(chars...)})
	f, err := Parse(withTables(t, data, extra...))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestArabicFormsPerGlyph(t *testing.T) {
	// space = glyph 1, alef U+0627 = glyph 2, beh U+0628 = glyph 3 (the cmap
	// wants characters in order).
	tags := []string{"isol", "fina", "medi", "init"}
	gsub := multiLayout(tags, []int{3, 3, 3, 3}, []int{11, 12, 13, 14})
	f := joiningFont(t, []rune{' ', 0x0627, 0x0628}, fonttest.Table{Tag: "GSUB", Data: gsub})
	for _, tc := range []struct {
		text string
		want []GlyphID // visual order (right to left)
	}{
		{"\u0628", []GlyphID{11}},
		{"\u0628\u0628", []GlyphID{12, 14}},
		{"\u0628\u0628\u0628", []GlyphID{12, 13, 14}},
		{"\u0628\u0627", []GlyphID{2, 14}},      // alef ends the word: beh is initial
		{"\u0628 \u0628", []GlyphID{11, 1, 11}}, // a space breaks the join
		// ZWNJ breaks a join, ZWJ forces one; neither shows a glyph.
		{"\u0628\u200c\u0628", []GlyphID{11, 1, 11}},
		{"\u0628\u200d", []GlyphID{1, 14}},
	} {
		r := shapeString(t, f, tc.text)
		if r.Script != "Arab" || r.Direction != DirectionRTL {
			t.Errorf("%q: script %q direction %v", tc.text, r.Script, r.Direction)
		}
		if !reflect.DeepEqual(r.Glyphs, tc.want) {
			t.Errorf("%q: glyphs %v, want %v", tc.text, r.Glyphs, tc.want)
		}
	}
	// Turning a form feature off leaves the letter in its nominal form.
	off, _ := ParseFeature("-init")
	r := shapeString(t, f, "\u0628\u0628", WithFeatures(off))
	if want := []GlyphID{12, 3}; !reflect.DeepEqual(r.Glyphs, want) {
		t.Errorf("-init: glyphs %v, want %v", r.Glyphs, want)
	}
}

// A Syriac Alaph after a letter that does not join forward takes fin2, or fin3
// after Dalath or Rish; a font without those features leaves it plain, as
// hb-shape does (TestSyriacMissingForms compares whole runs).
func TestSyriacAlaphForms(t *testing.T) {
	// Alaph U+0710 = glyph 1, dalath U+0715 = 2, waw U+0718 = 3.
	chars := []rune{0x0710, 0x0715, 0x0718}
	with := multiLayout([]string{"isol", "fina", "fin2", "fin3"}, []int{1, 1, 1, 1}, []int{21, 22, 23, 24})
	f := joiningFont(t, chars, fonttest.Table{Tag: "GSUB", Data: with})
	without := multiLayout([]string{"isol", "fina"}, []int{1, 1}, []int{21, 22})
	g := joiningFont(t, chars, fonttest.Table{Tag: "GSUB", Data: without})
	for _, tc := range []struct {
		face ShapeFont
		text string
		want []GlyphID
	}{
		{f, "\u0710", []GlyphID{21}},
		{f, "\u0715\u0710", []GlyphID{24, 2}},
		{f, "\u0718\u0710", []GlyphID{23, 3}},
		{g, "\u0715\u0710", []GlyphID{1, 2}},
		{g, "\u0718\u0710", []GlyphID{1, 3}},
	} {
		r := shapeString(t, tc.face, tc.text)
		if r.Script != "Syrc" || !reflect.DeepEqual(r.Glyphs, tc.want) {
			t.Errorf("%q: script %q glyphs %v, want %v", tc.text, r.Script, r.Glyphs, tc.want)
		}
	}
}
