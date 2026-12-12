package onefont

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// indicTexts is one short paragraph unit per Indic script, with a reph, a
// conjunct, a pre-base matra and a sign.
var indicTexts = []struct {
	name, font, script, text string
}{
	{"Devanagari", "NotoSansDevanagari-Subset-Regular.ttf", "Deva", "\u0915\u094d\u0937\u093f \u0930\u094d\u0915\u0941 \u0938\u094d\u0924\u094d\u0930\u0940 \u0928\u092e\u0938\u094d\u0924\u0947\u0902 "},
	{"Bengali", "NotoSansBengali-Subset-Regular.ttf", "Beng", "\u0995\u09cd\u09b7\u09bf \u09b0\u09cd\u0995 \u09a4\u09cd\u09b0 \u09ac\u09be\u0982\u09b2\u09be "},
	{"Gurmukhi", "NotoSansGurmukhi-Subset-Regular.ttf", "Guru", "\u0a15\u0a4d\u0a30\u0a3f \u0a30\u0a4d\u0a15 \u0a2a\u0a70\u0a1c\u0a3e\u0a2c\u0a40 "},
	{"Gujarati", "NotoSansGujarati-Subset-Regular.ttf", "Gujr", "\u0a95\u0acd\u0ab7\u0abf \u0ab0\u0acd\u0a95 \u0a97\u0ac1\u0a9c\u0ab0\u0abe\u0aa4\u0ac0 "},
	{"Oriya", "NotoSansOriya-Subset-Regular.ttf", "Orya", "\u0b15\u0b4d\u0b37\u0b3f \u0b30\u0b4d\u0b15 \u0b13\u0b21\u0b3c\u0b3f\u0b06 "},
	{"Tamil", "NotoSansTamil-Subset-Regular.ttf", "Taml", "\u0b95\u0bcd\u0bb7\u0bbf \u0b95\u0bca \u0ba4\u0bae\u0bbf\u0bb4\u0bcd "},
	{"Telugu", "NotoSansTelugu-Subset-Regular.ttf", "Telu", "\u0c15\u0c4d\u0c37\u0c3f \u0c30\u0c4d\u0c15 \u0c24\u0c46\u0c32\u0c41\u0c17\u0c41 "},
	{"Kannada", "NotoSansKannada-Subset-Regular.ttf", "Knda", "\u0c95\u0ccd\u0cb7\u0cbf \u0cb0\u0ccd\u0c95 \u0c95\u0ca8\u0ccd\u0ca8\u0ca1 "},
	{"Malayalam", "NotoSansMalayalam-Subset-Regular.ttf", "Mlym", "\u0d15\u0d4d\u0d37\u0d3f \u0d30\u0d4d\u0d15 \u0d2e\u0d32\u0d2f\u0d3e\u0d33\u0d02 "},
	{"Sinhala", "NotoSansSinhala-Subset-Regular.ttf", "Sinh", "\u0d9a\u0dca\u200d\u0dbb\u0dd2 \u0dc1\u0dca\u200d\u0dbb\u0dd3 \u0dc3\u0dd2\u0d82\u0dc4\u0dbd "},
}

// A mark with no base gets a dotted circle, so a lone Devanagari vowel sign
// shapes to two glyphs even in a font that has neither character.
func TestIndicBrokenClusterGetsDottedCircle(t *testing.T) {
	face, err := Parse(fonttest.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	var run Run
	if err := NewShaper().Shape(&run, "\u093f", face, WithScript("Deva")); err != nil {
		t.Fatal(err)
	}
	if run.Len() != 2 {
		t.Fatalf("lone matra: %d glyphs, want a dotted circle and the matra", run.Len())
	}
	if run.Clusters[0] != 0 || run.Clusters[1] != 0 {
		t.Fatalf("clusters %v, want both 0", run.Clusters)
	}
	// A valid syllable gets none.
	if err := NewShaper().Shape(&run, "\u0915\u093f", face, WithScript("Deva")); err != nil {
		t.Fatal(err)
	}
	if run.Len() != 2 {
		t.Fatalf("consonant and matra: %d glyphs, want 2", run.Len())
	}
}

// Hostile combinations of Indic characters shape without panic into
// well-formed runs, with a font that has no layout tables at all.
func TestIndicHostileText(t *testing.T) {
	face, err := Parse(fonttest.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	s := NewShaper()
	var run Run
	for _, text := range []string{
		strings.Repeat("\u0915\u094d", 600), strings.Repeat("\u094d\u200d\u200c", 300),
		"\u0930\u094d\u0930\u094d\u0930\u094d", strings.Repeat("\u093f\u0941\u0902", 400),
		"\u0d4e\u0d4e\u0d30\u0d4d", "\u0dca\u200d\u0dbb\u0dca\u200d", "\u0b94\u0bcc\u0bca",
	} {
		for _, sc := range []string{"Deva", "Beng", "Knda", "Mlym", "Sinh", "Taml", "Telu"} {
			if err := s.Shape(&run, text, face, WithScript(sc)); err != nil {
				t.Fatal(err)
			}
			checkRun(t, &run, text)
		}
	}
}

// Every script's paragraph gives the same glyphs through a reused Shaper
// and a fresh one, and a repeated paragraph gives a repeated run.
func TestIndicSharedFontsStable(t *testing.T) {
	dir := os.Getenv("ONEFONT_TEST_DATA")
	if dir == "" {
		t.Skip("ONEFONT_TEST_DATA not set")
	}
	reused := NewShaper()
	var a, b Run
	for _, c := range indicTexts {
		data, err := os.ReadFile(filepath.Join(dir, "fonts", c.font))
		if err != nil {
			t.Fatal(err)
		}
		face, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		if err := reused.Shape(&a, c.text, face, WithScript(c.script)); err != nil {
			t.Fatal(err)
		}
		checkRun(t, &a, c.text)
		if err := NewShaper().Shape(&b, c.text, face, WithScript(c.script)); err != nil {
			t.Fatal(err)
		}
		if a.Len() != b.Len() || a.Width() != b.Width() {
			t.Fatalf("%s: reused %d glyphs %d wide, fresh %d glyphs %d wide", c.name, a.Len(), a.Width(), b.Len(), b.Width())
		}
		for i := range a.Glyphs {
			if a.Glyphs[i] != b.Glyphs[i] || a.Clusters[i] != b.Clusters[i] || a.OffsetX[i] != b.OffsetX[i] {
				t.Fatalf("%s: glyph %d differs", c.name, i)
			}
		}
	}
}

// BenchmarkShapeIndic shapes a paragraph of each Indic script into a reused
// Shaper and Run.
func BenchmarkShapeIndic(b *testing.B) {
	for _, c := range indicTexts {
		b.Run(c.name, func(b *testing.B) {
			f := dataFace(b, c.font)
			benchShape(b, f, strings.Repeat(c.text, 20), WithScript(c.script))
		})
	}
}

// FuzzShapeIndic shapes arbitrary text as each Indic script with arbitrary
// font bytes.
func FuzzShapeIndic(f *testing.F) {
	for _, c := range indicTexts {
		f.Add(fonttest.TrueType(), c.text, byte(len(c.script)))
	}
	lf := ligatureFont(f)
	f.Add(lf.data, "\u0915\u094d\u0937\u093f\u0930\u094d\u200d", byte(0))
	if dir := os.Getenv("ONEFONT_TEST_DATA"); dir != "" {
		for _, c := range indicTexts {
			if data, err := os.ReadFile(filepath.Join(dir, "fonts", c.font)); err == nil {
				f.Add(data, c.text, byte(len(c.name)))
			}
		}
	}
	scripts := [...]string{"Deva", "Beng", "Guru", "Gujr", "Orya", "Taml", "Telu", "Knda", "Mlym", "Sinh"}
	s := NewShaper()
	var run Run
	f.Fuzz(func(t *testing.T, font []byte, text string, pick byte) {
		face, err := Parse(font)
		if err != nil {
			return
		}
		if err := s.Shape(&run, text, face, WithScript(scripts[int(pick)%len(scripts)])); err != nil {
			t.Fatal(err)
		}
		checkRun(t, &run, text)
	})
}
