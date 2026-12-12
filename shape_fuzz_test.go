package onefont

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// checkRun verifies what every Run must satisfy, whatever the font held.
func checkRun(t testing.TB, r *Run, text string) {
	t.Helper()
	n := len(r.Glyphs)
	if len(r.Clusters) != n || len(r.AdvanceX) != n || len(r.AdvanceY) != n || len(r.OffsetX) != n || len(r.OffsetY) != n {
		t.Fatalf("slices out of step: %d %d %d %d %d %d", n, len(r.Clusters), len(r.AdvanceX), len(r.AdvanceY), len(r.OffsetX), len(r.OffsetY))
	}
	starts := make(map[int]bool, len(text))
	for off := range text {
		starts[off] = true
	}
	for i, c := range r.Clusters {
		if !starts[c] {
			t.Fatalf("glyph %d: cluster %d is not the start of a character of %q", i, c, text)
		}
		if i == 0 {
			continue
		}
		p := r.Clusters[i-1]
		if r.Direction == DirectionLTR && c < p || r.Direction == DirectionRTL && c > p {
			t.Fatalf("glyph %d: cluster %d after %d breaks the %v order: %v", i, c, p, r.Direction, r.Clusters)
		}
	}
}

func addShapeSeeds(f *testing.F) {
	f.Add(fonttest.TrueType(), "ABAB \u0301\u200d", byte(0))
	f.Add(fonttest.CFF(), "AB\u05d0\u05b0", byte(1))
	f.Add(fonttest.VariableTrueType(true), "AAB", byte(2))
	f.Add(fonttest.CFF2(), "BA", byte(4))
	// Faces with no GPOS table place marks from glyph boxes.
	f.Add(fonttest.TrueType(), "A\u0323\u0301\u0301\u035c B\u0345\u05b0\u05c1", byte(1))
	f.Add(fonttest.CFF(), "A\u0323\u0301\u0301\u035d B\u0345", byte(0))
	if dir := os.Getenv("ONEFONT_TEST_DATA"); dir != "" {
		for _, name := range []string{"NotoSans-Shaping-Subset.ttf", "NotoSansHebrew-Subset-Regular.ttf", "NotoSansCJK-Subset.otf", "NotoSansArabic-Subset-Regular.ttf",
			"nogpos/NotoSans-Shaping-NoGPOS.ttf", "nogpos/NotoSansHebrew-NoGPOS.ttf", "nogpos/NotoSansArabic-NoGPOS.ttf"} {
			if data, err := os.ReadFile(filepath.Join(dir, "fonts", name)); err == nil {
				f.Add(data, "Efficient fi \u05d0\u05b0\u05bc \u3042\u6f22 e\u0301\u0323 \u0644\u0627\u064e\u0651\u0654", byte(1))
			}
		}
	}
}

// FuzzShape shapes arbitrary text with arbitrary font bytes: nothing may
// panic, every run must be well formed with clusters monotone in its
// direction, and a second shaping into a reused Run and Shaper must give the
// same glyphs.
func FuzzShape(f *testing.F) {
	addShapeSeeds(f)
	// A font with layout tables the lookups can find, so mutations reach the
	// lookup engine from the first byte.
	lf := ligatureFont(f)
	f.Add(lf.data, "ABABA", byte(0))
	f.Add(lf.data, "ABAB", byte(1))
	s := NewShaper()
	var reused Run
	f.Fuzz(func(t *testing.T, font []byte, text string, flags byte) {
		face, err := Parse(font)
		if err != nil {
			return
		}
		var sf Font = face
		if face.IsVariable() && flags&4 != 0 {
			var vars []Variation
			for _, a := range face.Axes() {
				vars = append(vars, Variation{a.Tag, a.Min + (a.Max-a.Min)*float32(flags>>3&7)/7})
			}
			if in, err := face.Instance(vars...); err == nil {
				sf = in
			}
		}
		opts := []ShapeOption{WithDirection(Direction(flags & 3 % 3))}
		if flags&0x40 != 0 {
			opts = append(opts, WithScript("Hebr"))
		}
		if flags&0x80 != 0 {
			opts = append(opts, WithFeatures(Feature{MakeTag("liga"), 0}, Feature{MakeTag("kern"), 0}, Feature{MakeTag("salt"), 3}))
		}
		fresh := new(Run)
		if err := NewShaper().Shape(fresh, text, sf, opts...); err != nil {
			t.Fatal(err)
		}
		checkRun(t, fresh, text)
		if err := s.Shape(&reused, text, sf, opts...); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(fresh.Glyphs, reused.Glyphs) || !slices.Equal(fresh.Clusters, reused.Clusters) ||
			!slices.Equal(fresh.AdvanceX, reused.AdvanceX) || !slices.Equal(fresh.OffsetX, reused.OffsetX) ||
			!slices.Equal(fresh.OffsetY, reused.OffsetY) {
			t.Fatalf("a reused Shaper and Run gave a different result:\n fresh  %+v\n reused %+v", *fresh, reused)
		}
	})
}

// TestShapeSharedFonts shapes assorted text with every shared font and checks the
// runs are well formed, a cheap sweep of real fonts for panics.
func TestShapeSharedFonts(t *testing.T) {
	dir := os.Getenv("ONEFONT_TEST_DATA")
	if dir == "" {
		t.Skip("ONEFONT_TEST_DATA not set")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "fonts", "*.[ot]t[fc]"))
	texts := []string{
		"Efficient office fi ffl AV To", "e\u0301\u0323 a\u0308\u0304", "\u05d0\u05b0\u05bc\u05c1 \u05d1\u05b7",
		"\u0627\u0644\u0644\u0647 \u0628\u0633\u0645", "\u0644\u0627\u200d\u0644\u200c\u0627\u064e\u0651\u0654\u0655\u0640 \u0710\u0715\u0710\u07ca\u07cb", "\u0915\u094d\u0937\u093f \u0930\u094d\u0915", "\u0e01\u0e33 \u0e48\u0e33", "\u1780\u17d2\u1798",
		"\u1000\u103c\u103a", "\u3042\u6f22\u5b57\uff21", "A\u200dB\u200cC", "\U0001F600\U0001F3FB\u200d\U0001F468", "\x00\x01\xff",
	}
	s := NewShaper()
	var run Run
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		n, _ := NumFaces(data)
		for fi := range max(n, 1) {
			face, err := Parse(data, WithFace(fi))
			if err != nil {
				continue
			}
			for _, text := range texts {
				for _, d := range []Direction{DirectionLTR, DirectionRTL, DirectionAuto} {
					if err := s.Shape(&run, text, face, WithDirection(d)); err != nil {
						t.Fatal(err)
					}
					checkRun(t, &run, text)
				}
			}
		}
	}
}
