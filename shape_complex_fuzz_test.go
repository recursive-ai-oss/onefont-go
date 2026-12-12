package onefont

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// complexScripts are the scripts the Universal Shaping Engine, Khmer,
// Myanmar, Tibetan, Thai/Lao and Hangul shapers handle, and Syriac and N'Ko
// of the cursive shaper, with text that reaches their reordering,
// dotted-circle and stretching paths.
var complexScripts = []struct{ script, text, font string }{
	{"Bali", "\u1b13\u1b44\u1b2d\u1b3e\u1b13\u1b3f\u1b04\u1b36\u1b3b\u1b35 \u1b35\u1b13", "NotoSansBalinese-Subset-Regular.ttf"},
	{"Java", "\ua98f\ua9c0\ua98f\ua9ba\ua982\ua981\ua9b3\ua9b6\u200d\u200c\ua9ba", "NotoSansJavanese-Subset-Regular.ttf"},
	{"Khmr", "\u1780\u17d2\u179a\u17c1\u17be\u17c9\u17b6\u17d2\u200d\u17d2 \u17c6\u17cc\u17d2\u1781", "NotoSansKhmer-Subset-Regular.ttf"},
	{"Mymr", "\u1004\u103a\u1039\u1000\u1039\u1000\u103b\u103c\u103d\u1031\u1031\u102d\u102f\u1036\u102c\u200c\u1031 \u103a", "NotoSansMyanmar-Subset-Regular.ttf"},
	{"Tibt", "\u0f56\u0f66\u0f92\u0fb2\u0f74\u0f66\u0f0b\u0f72\u0f71\u0f73\u0f7c\u0f7e", "NotoSerifTibetan-Subset-Regular.ttf"},
	{"Thai", "\u0e01\u0e48\u0e33\u0e33\u0e31\u0e48\u0e33 \u0e33", "NotoSansThai-Subset-Regular.ttf"},
	{"Hang", "\u1100\u1161\u11a8\u1100\u1161\u1112\u1161\u11ab\uac02\uac00\u11a9\u115f\u1160\u1113\u1161\u3164\ud7b0\u1161", "NotoSansCJKkr-Subset-Hangul.otf"},
	{"Syrc", "\u0710\u070f\u0712\u0710\u0715\u0710\u0712\u0732\u0710\u071f\u0710 \u070f\u0715\u0710\u200c\u0710", "NotoSansSyriac-Subset-Regular.ttf"},
	{"Nkoo", "\u07eb\u07ca\u07eb\u200c\u07ec\u07f2 \u07eb", "NotoSansNKo-Subset-Regular.ttf"},
	{"Laoo", "\u0e81\u0ec8\u0eb3\u0eb3\u0eb1\u0ec9\u0eb3 \u0eb3", "NotoSansLao-Subset-Regular.ttf"},
}

// FuzzShapeComplex shapes text of the complex scripts with arbitrary font
// bytes: no panic, well-formed runs, and a reused Shaper agrees with a fresh
// one.
func FuzzShapeComplex(f *testing.F) {
	for i, c := range complexScripts {
		f.Add(fonttest.TrueType(), c.text, byte(i))
		if dir := os.Getenv("ONEFONT_TEST_DATA"); dir != "" {
			if data, err := os.ReadFile(filepath.Join(dir, "fonts", c.font)); err == nil {
				f.Add(data, c.text, byte(i))
			}
		}
	}
	lf := ligatureFont(f)
	f.Add(lf.data, "ABABA\u0e33\u1780\u17d2\u179a", byte(5))
	s := NewShaper()
	var reused Run
	f.Fuzz(func(t *testing.T, font []byte, text string, sel byte) {
		face, err := Parse(font)
		if err != nil {
			return
		}
		opts := []ShapeOption{WithScript(complexScripts[int(sel)%len(complexScripts)].script)}
		fresh := new(Run)
		if err := NewShaper().Shape(fresh, text, face, opts...); err != nil {
			t.Fatal(err)
		}
		checkRun(t, fresh, text)
		if err := s.Shape(&reused, text, face, opts...); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(fresh.Glyphs, reused.Glyphs) || !slices.Equal(fresh.Clusters, reused.Clusters) ||
			!slices.Equal(fresh.AdvanceX, reused.AdvanceX) || !slices.Equal(fresh.OffsetX, reused.OffsetX) ||
			!slices.Equal(fresh.OffsetY, reused.OffsetY) {
			t.Fatalf("a reused Shaper and Run gave a different result:\n fresh  %+v\n reused %+v", *fresh, reused)
		}
	})
}

// TestShapeComplexSharedFonts shapes every script's text with its own font and
// checks the run: a sweep of the real fonts for panics and broken clusters.
func TestShapeComplexSharedFonts(t *testing.T) {
	dir := os.Getenv("ONEFONT_TEST_DATA")
	if dir == "" {
		t.Skip("ONEFONT_TEST_DATA not set")
	}
	s := NewShaper()
	var run Run
	for _, c := range complexScripts {
		data, err := os.ReadFile(filepath.Join(dir, "fonts", c.font))
		if err != nil {
			t.Fatal(err)
		}
		face, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		// Every prefix and suffix of the text: all the ways a cluster can be
		// cut short or start with a mark.
		rs := []rune(c.text)
		for i := range rs {
			for _, text := range []string{string(rs[i:]), string(rs[:i+1])} {
				if err := s.Shape(&run, text, face, WithScript(c.script)); err != nil {
					t.Fatal(err)
				}
				checkRun(t, &run, text)
			}
		}
	}
}
