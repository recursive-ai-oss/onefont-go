package onefont

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// A ligature never forms across two runs: each run is shaped alone.
func TestShapeRunsAreShapedAlone(t *testing.T) {
	f := ligatureFont(t)
	s := NewShaper()
	runs := []TextRun{{0, 1, DirectionLTR}, {1, 3, DirectionLTR}}
	var got [][]GlyphID
	var clusters [][]int
	for sr, err := range s.ShapeRuns("ABA", f, runs) {
		r := mustRun(t, sr, err)
		got = append(got, append([]GlyphID(nil), r.Glyphs...))
		clusters = append(clusters, append([]int(nil), r.Clusters...))
	}
	// A | B A: no A B ligature, and the second run's clusters count from the
	// start of the text.
	if want := [][]GlyphID{{1}, {2, 1}}; !reflect.DeepEqual(got, want) {
		t.Errorf("glyphs %v, want %v", got, want)
	}
	if want := [][]int{{0}, {1, 2}}; !reflect.DeepEqual(clusters, want) {
		t.Errorf("clusters %v, want %v", clusters, want)
	}
	// As one run the pair ligates.
	r, _ := Shape("ABA", f)
	if r.Glyphs[0] != 6 {
		t.Fatalf("control: %v", r.Glyphs)
	}
}

// A run with no script of its own takes the script of the run before it.
func TestShapeRunsCarryTheScript(t *testing.T) {
	f := ligatureFont(t)
	s := NewShaper()
	text := "\u0627\u06311 \u0662"
	runs := []TextRun{{0, 4, DirectionRTL}, {4, 5, DirectionRTL}, {5, len(text), DirectionRTL}}
	var scripts []string
	for sr, err := range s.ShapeRuns(text, f, runs) {
		r := mustRun(t, sr, err)
		scripts = append(scripts, r.Script)
	}
	if want := []string{"Arab", "Arab", "Arab"}; !reflect.DeepEqual(scripts, want) {
		t.Errorf("scripts %v, want %v", scripts, want)
	}
	// The first run takes the default script; WithScript fixes every run.
	scripts = scripts[:0]
	for sr, err := range s.ShapeRuns("12 3", f, []TextRun{{0, 2, 0}, {2, 4, 0}}, WithDefaultScript("Deva")) {
		r := mustRun(t, sr, err)
		scripts = append(scripts, r.Script)
	}
	if want := []string{"Deva", "Deva"}; !reflect.DeepEqual(scripts, want) {
		t.Errorf("default script: %v, want %v", scripts, want)
	}
	scripts = scripts[:0]
	for sr, err := range s.ShapeRuns("\u0627 A", f, []TextRun{{0, 2, 0}, {2, 3, 0}}, WithScript("Hebr")) {
		r := mustRun(t, sr, err)
		scripts = append(scripts, r.Script)
	}
	if want := []string{"Hebr", "Hebr"}; !reflect.DeepEqual(scripts, want) {
		t.Errorf("forced script: %v, want %v", scripts, want)
	}
	// No script anywhere: Common.
	for sr, err := range s.ShapeRuns("12", f, []TextRun{{0, 2, 0}}) {
		r := mustRun(t, sr, err)
		if r.Script != "Zyyy" {
			t.Errorf("script %q, want Zyyy", r.Script)
		}
	}
}

// Hostile bounds never panic and give empty runs.
func TestShapeRunsBounds(t *testing.T) {
	f := ligatureFont(t)
	s := NewShaper()
	n := 0
	for sr, err := range s.ShapeRuns("AB", f, []TextRun{{-5, 100, 0}, {3, 1, 0}, {100, 200, 0}, {1, 1, 0}}) {
		r := mustRun(t, sr, err)
		if n > 0 && r.Len() != 0 {
			t.Errorf("run %d has %d glyphs, want none", n, r.Len())
		}
		n++
	}
	if n != 4 {
		t.Errorf("%d runs yielded, want 4", n)
	}
	errs := 0
	for sr, err := range s.ShapeRuns("AB", nil, []TextRun{{0, 1, 0}, {1, 2, 0}}) {
		if !errors.Is(err, ErrInvalidArgument) || sr.Run != nil {
			t.Errorf("nil font: %+v, %v", sr, err)
		}
		errs++
	}
	if errs != 1 {
		t.Errorf("nil font: %d errors yielded, want one that ends the iteration", errs)
	}
}

// Each glyph names the character it was made from; a ligature has its first.
func TestOrigins(t *testing.T) {
	f := ligatureFont(t)
	r, _ := Shape("ABAé", f, WithOrigins())
	if want := []int{0, 2, 3}; !reflect.DeepEqual(r.Origins, want) {
		t.Errorf("origins %v (glyphs %v), want %v", r.Origins, r.Glyphs, want)
	}
	if plain, _ := Shape("AB", f); len(plain.Origins) != 0 {
		t.Errorf("origins without WithOrigins: %v", plain.Origins)
	}
	// A right-to-left run of a left-to-right script is shaped in reading
	// order and comes back in visual order, origins following the glyphs.
	r, _ = Shape("AB", f, WithDirection(DirectionRTL), WithOrigins())
	if !reflect.DeepEqual(r.Clusters, []int{1, 0}) || !reflect.DeepEqual(r.Origins, []int{1, 0}) {
		t.Errorf("rtl clusters %v origins %v", r.Clusters, r.Origins)
	}
}

// The second letter of a flag is in the cluster of the first.
func TestRegionalIndicatorPairs(t *testing.T) {
	f := ligatureFont(t)
	text := "\U0001F1E6\U0001F1FA\U0001F1E6\U0001F1FA\U0001F1E6A"
	r, _ := Shape(text, f)
	want := []int{0, 0, 8, 8, 16, 20}
	if !reflect.DeepEqual(r.Clusters, want) {
		t.Errorf("clusters %v, want %v", r.Clusters, want)
	}
}

// Origins and the shaped runs of every shared font stay in step with the text.
func TestOriginsSharedScripts(t *testing.T) {
	dir := os.Getenv("ONEFONT_TEST_DATA")
	if dir == "" {
		t.Skip("ONEFONT_TEST_DATA not set")
	}
	for _, c := range indicTexts {
		data, err := os.ReadFile(filepath.Join(dir, "fonts", c.font))
		if err != nil {
			t.Fatal(err)
		}
		face, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		r, err := Shape(c.text, face, WithScript(c.script), WithOrigins())
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Origins) != r.Len() {
			t.Fatalf("%s: %d origins for %d glyphs", c.name, len(r.Origins), r.Len())
		}
		starts := map[int]bool{}
		for off := range c.text {
			starts[off] = true
		}
		for i, o := range r.Origins {
			if !starts[o] {
				t.Fatalf("%s: origin %d of glyph %d is not a character start", c.name, o, i)
			}
		}
	}
}

func FuzzShapeRuns(f *testing.F) {
	lf := ligatureFont(f)
	f.Add("ABA \u0627\u0631 12", byte(3), byte(5))
	f.Add("\u0915\u094d\u0937\u093f", byte(1), byte(2))
	f.Add("\U0001F1E6\U0001F1FA\xff", byte(0), byte(9))
	s := NewShaper()
	f.Fuzz(func(t *testing.T, text string, a, b byte) {
		runs := []TextRun{{0, int(a) - 8, Direction(a % 3)}, {int(a) - 8, int(b), Direction(b % 3)}, {int(b) - 3, len(text) + 4, DirectionRTL}}
		for tr, err := range s.ShapeRuns(text, lf, runs, WithOrigins()) {
			if err != nil {
				t.Fatal(err)
			}
			r := tr.Run
			if len(r.Origins) != r.Len() {
				t.Fatalf("run %v: %d origins for %d glyphs", tr, len(r.Origins), r.Len())
			}
			for _, o := range r.Origins {
				if o < 0 || o > len(text) {
					t.Fatalf("origin %d outside text of %d bytes", o, len(text))
				}
			}
			for _, c := range r.Clusters {
				if c < 0 || c > len(text) {
					t.Fatalf("cluster %d outside text of %d bytes", c, len(text))
				}
			}
		}
	})
}

// BenchmarkShapeRuns shapes a mixed paragraph as bidi runs, carrying the
// script along, into a reused Shaper.
func BenchmarkShapeRuns(b *testing.B) {
	f := dataFace(b, "NotoSans-Bidi-Subset.ttf")
	text := "Hello \u0627\u0644\u0633\u0644\u0627\u0645 12 world \u0627\u0644\u0639\u0631\u0628\u064a\u0629. "
	var runs []TextRun
	para := ""
	for i := 0; i < 20; i++ {
		para += text
	}
	// One run per script stretch: Latin, Arabic, digits and Latin, Arabic.
	off := 0
	for i := 0; i < 20; i++ {
		l1 := len("Hello ")
		l2 := len("\u0627\u0644\u0633\u0644\u0627\u0645 ")
		l3 := len("12 world ")
		runs = append(runs, TextRun{off, off + l1, DirectionLTR}, TextRun{off + l1, off + l1 + l2, DirectionRTL},
			TextRun{off + l1 + l2, off + l1 + l2 + l3, DirectionLTR}, TextRun{off + l1 + l2 + l3, off + len(text), DirectionRTL})
		off += len(text)
	}
	s := NewShaper()
	n := 0
	for sr, err := range s.ShapeRuns(para, f, runs) {
		r := mustRun(b, sr, err)
		n += r.Len()
	}
	if n == 0 {
		b.Fatal("no glyphs")
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(para)))
	for b.Loop() {
		for sr, err := range s.ShapeRuns(para, f, runs) {
			r := mustRun(b, sr, err)
			n += r.Len()
		}
	}
}

// mustRun returns the Run of a yielded ShapedRun, failing the test on an error.
func mustRun(t testing.TB, sr ShapedRun, err error) *Run {
	t.Helper()
	if err != nil || sr.Run == nil {
		t.Fatalf("ShapeRuns yielded %+v, %v", sr, err)
	}
	return sr.Run
}
