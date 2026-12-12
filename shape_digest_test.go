package onefont

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/otlayout"
)

// Skipping glyphs and subtables a lookup cannot start at must not change a
// result: random strings of each font's own characters shape the same with
// plans that try everything.
func TestStartDigestsKeepResults(t *testing.T) {
	paths := []string{"testdata/fonts/LiberationSans-Regular.ttf"}
	for _, dir := range []string{os.Getenv("ONEFONT_TEST_FONTS"), filepath.Join(os.Getenv("ONEFONT_TEST_DATA"), "fonts")} {
		m, _ := filepath.Glob(filepath.Join(dir, "*.[to]t[fc]"))
		paths = append(paths, m...)
		if len(m) > 0 {
			break
		}
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := Parse(data)
		if err != nil {
			continue // collections and unusual files are not this test's business
		}
		var covered []rune
		for r := rune(0x20); r < 0x10000; r++ {
			if f.GlyphIndex(r) != 0 && (r < 0xD800 || r >= 0xE000) {
				covered = append(covered, r)
			}
		}
		if len(covered) == 0 {
			continue
		}
		seed := uint64(0x9E3779B97F4A7C15)
		next := func() uint64 {
			seed ^= seed << 13
			seed ^= seed >> 7
			seed ^= seed << 17
			return seed
		}
		var texts []string
		for range 300 {
			n := 1 + int(next()%24)
			// Draw from a small window of the font's characters so that runs of one
			// script, which the shapers act on, are common.
			base := int(next() % uint64(len(covered)))
			rs := make([]rune, n)
			for i := range rs {
				if next()%8 == 0 {
					rs[i] = covered[next()%uint64(len(covered))]
				} else {
					rs[i] = covered[(base+int(next()%48))%len(covered)]
				}
			}
			texts = append(texts, string(rs))
		}
		shapeAll := func() []*Run {
			s := NewShaper()
			var out []*Run
			for _, tx := range texts {
				for _, d := range []Direction{DirectionAuto, DirectionRTL} {
					r := new(Run)
					if err := s.Shape(r, tx, f, WithDirection(d), WithOrigins()); err != nil {
						r = &Run{}
					}
					out = append(out, r)
				}
			}
			return out
		}
		otlayout.NoStartDigests = true
		want := shapeAll()
		otlayout.NoStartDigests = false
		got := shapeAll()
		for i := range want {
			if !reflect.DeepEqual(want[i], got[i]) {
				t.Fatalf("%s: text %q differs:\nwithout digests %+v\nwith digests    %+v", filepath.Base(path), texts[i/2], want[i], got[i])
			}
		}
	}
}
