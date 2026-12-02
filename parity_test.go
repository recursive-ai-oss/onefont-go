package onefont

import (
	"math"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

func TestKerningLegacyTable(t *testing.T) {
	f := mustParse(t, fonttest.TrueType())
	// The test font's kern table holds (1,2) = -30 and (2,3) = 15. The shaper
	// puts half of a legacy value (rounded down) into the left advance.
	for _, c := range []struct {
		l, r GlyphID
		want int
	}{{1, 2, -15}, {2, 3, 7}, {3, 1, 0}, {1, 1, 0}, {1, 900, 0}} {
		if got := f.Kerning(c.l, c.r); got != c.want {
			t.Errorf("Kerning(%d,%d) = %d, want %d", c.l, c.r, got, c.want)
		}
	}
	// A reused Shaper answers as a fresh one does.
	s := NewShaper()
	for range 3 {
		if got := s.Kerning(f, 1, 2); got != -15 {
			t.Errorf("Shaper.Kerning = %d", got)
		}
	}
	var nilFont ShapeFont
	if got := Kerning(nilFont, 1, 2); got != 0 {
		t.Errorf("Kerning(nil) = %d", got)
	}
}

func TestPathBounds(t *testing.T) {
	var p Path
	// A quadratic that bulges up to y=50 with its control point at y=100.
	p.MoveTo(0, 0)
	p.QuadTo(50, 100, 100, 0)
	p.Close()
	tight, control := p.Bounds()
	if tight != (Rect{0, 0, 100, 50}) {
		t.Errorf("quad tight = %v", tight)
	}
	if control != (Rect{0, 0, 100, 100}) {
		t.Errorf("quad control = %v", control)
	}

	// A cubic S-curve whose extrema lie inside the control box.
	var c Path
	c.MoveTo(0, 0)
	c.CubicTo(0, 100, 100, 100, 100, 0)
	c.Close()
	tight, control = c.Bounds()
	if tight.MinX != 0 || tight.MaxX != 100 || math.Abs(float64(tight.MaxY)-75) > 1e-4 || tight.MinY != 0 {
		t.Errorf("cubic tight = %v", tight)
	}
	if control != (Rect{0, 0, 100, 100}) {
		t.Errorf("cubic control = %v", control)
	}

	var empty Path
	if a, b := empty.Bounds(); a != (Rect{}) || b != (Rect{}) {
		t.Errorf("empty bounds = %v %v", a, b)
	}
}

func TestPathTransform(t *testing.T) {
	var p Path
	p.MoveTo(1, 2)
	p.QuadTo(3, 4, 5, 6)
	p.Close()
	// Rotate a quarter turn and move: (x, y) -> (-y + 10, x + 20).
	p.Transform(Affine{A: 0, B: 1, C: -1, D: 0, E: 10, F: 20})
	want := []Point{{8, 21}, {6, 23}, {4, 25}}
	got := []Point{p.Segments[0].Pts[0], p.Segments[1].Pts[0], p.Segments[1].Pts[1]}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("point %d = %v, want %v", i, got[i], want[i])
		}
	}
	if p.Segments[2].Kind != SegClose {
		t.Errorf("close lost")
	}
	if x, y := Identity.Apply(3, 4); x != 3 || y != 4 {
		t.Errorf("Identity moved a point: %v %v", x, y)
	}
}

func TestInstanceNamedAndVariations(t *testing.T) {
	f := mustParse(t, fonttest.VariableTrueType(true))
	in, ok, err := f.InstanceNamed("BOLD")
	if err != nil || !ok {
		t.Fatalf("InstanceNamed(BOLD) = %v %v", ok, err)
	}
	ref := mustInstance(t, f, wght(700))
	if got := in.Variations(); len(got) != 1 || got[0] != (Variation{MakeTag("wght"), 700}) {
		t.Errorf("Variations = %v", got)
	}
	if string(coordsKey(in.Coords())) != string(coordsKey(ref.Coords())) {
		t.Errorf("named instance coords %v, want %v", in.Coords(), ref.Coords())
	}
	if _, ok, _ := f.InstanceNamed("Light"); ok {
		t.Errorf("found an instance the font does not have")
	}

	// Values beyond the axis are reported clamped; an unnamed axis reports its default.
	if got := mustInstance(t, f, wght(1500)).Variations(); got[0].Value != 900 {
		t.Errorf("clamped Variations = %v", got)
	}
	if got := mustInstance(t, f).Variations(); got[0].Value != 400 {
		t.Errorf("default Variations = %v", got)
	}
	// An instance made from coordinates reports the values they stand for
	// (avar maps 650 to 0.75, so 0.75 comes back as 650).
	at, _ := f.InstanceAt([]int16{12288})
	if got := at.Variations(); math.Abs(got[0].Value-650) > 0.1 {
		t.Errorf("InstanceAt Variations = %v", got)
	}
	// A static face has none.
	if got := mustInstance(t, mustParse(t, fonttest.TrueType())).Variations(); got != nil {
		t.Errorf("static Variations = %v", got)
	}
}

func coordsKey(c []int16) []byte {
	b := make([]byte, 0, 2*len(c))
	for _, v := range c {
		b = append(b, byte(v), byte(v>>8))
	}
	return b
}

func TestInstanceBearingFollowsOutline(t *testing.T) {
	// Without an HVAR side bearing mapping the bearing at an instance is the
	// instance outline's left edge, which gvar moves.
	f := mustParse(t, fonttest.VariableTrueType(true))
	in := mustInstance(t, f, wght(900))
	_, c, err := in.GlyphBounds(1)
	if err != nil {
		t.Fatal(err)
	}
	_, lsb := in.HMetrics(1)
	if lsb != roundHalfUp(float64(c.MinX)) {
		t.Errorf("lsb = %d, outline xMin = %v", lsb, c.MinX)
	}
	// At the default design the bearing is hmtx's.
	_, d := f.HMetrics(1)
	if _, lsb0 := mustInstance(t, f).HMetrics(1); lsb0 != d {
		t.Errorf("default lsb = %d, want %d", lsb0, d)
	}
}

func TestProperties(t *testing.T) {
	for _, c := range []struct {
		r    rune
		want JoiningType
	}{{0x628, JoiningDual}, {0x627, JoiningRight}, {0x64B, JoiningTransparent}, {0x640, JoiningCauses}, {'a', JoiningNone}, {0x10FFFF, JoiningNone}, {-1, JoiningNone}} {
		if got := JoiningTypeOf(c.r); got != c.want {
			t.Errorf("JoiningTypeOf(%U) = %v, want %v", c.r, got, c.want)
		}
	}
	for _, c := range []struct {
		r    rune
		want bool
	}{{0x3042, true}, {0xFF21, true}, {0xFF71, true}, {'a', false}, {0x00A1, false}, {0xE000, false}} {
		if got := IsEastAsianWide(c.r); got != c.want {
			t.Errorf("IsEastAsianWide(%U) = %v", c.r, got)
		}
	}
	for _, c := range []struct {
		r    rune
		want bool
	}{{0x915, true}, {0x1780, true}, {0x1000, true}, {0xF40, true}, {0xE01, false}, {0xE81, false}, {'a', false}, {0x627, false}, {0x4E00, false}} {
		if got := IsSyllableScript(c.r); got != c.want {
			t.Errorf("IsSyllableScript(%U) = %v", c.r, got)
		}
	}
}

func TestNextBreak(t *testing.T) {
	var s Segmenter
	text := "Hi there. Bye."
	for _, c := range []struct{ after, word, sentence int }{
		{0, 2, 10}, {2, 3, 10}, {3, 8, 10}, {8, 9, 10}, {9, 10, 10}, {10, 13, 14}, {13, 14, 14}, {14, 14, 14}, {50, 14, 14},
	} {
		if got := s.NextWordBreak(text, c.after); got != c.word {
			t.Errorf("NextWordBreak(%d) = %d, want %d", c.after, got, c.word)
		}
		if got := s.NextSentenceBreak(text, c.after); got != c.sentence {
			t.Errorf("NextSentenceBreak(%d) = %d, want %d", c.after, got, c.sentence)
		}
	}
	r := []rune("héllo wörld")
	if got := s.NextWordBreakRunes(r, 0); got != 5 {
		t.Errorf("NextWordBreakRunes = %d", got)
	}
	if got := s.NextWordBreak("héllo", 0); got != 6 {
		t.Errorf("NextWordBreak bytes = %d", got)
	}
	if got := s.NextWordBreak("", 0); got != 0 {
		t.Errorf("empty = %d", got)
	}
}

// FuzzGeometryAndKerning reads bounds, kerning and variation values from
// whatever faces the bytes yield, and checks them for determinism.
func FuzzGeometryAndKerning(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		face, err := Parse(data)
		if err != nil {
			return
		}
		s := NewShaper()
		for g := range min(face.NumGlyphs(), 8) {
			tight, control, err := face.GlyphBounds(GlyphID(g))
			if err != nil {
				continue
			}
			if tight.MinX < control.MinX-1e-3 || tight.MaxX > control.MaxX+1e-3 || tight.MinY < control.MinY-1e-3 || tight.MaxY > control.MaxY+1e-3 {
				t.Fatalf("glyph %d: tight %v outside control %v", g, tight, control)
			}
			a := s.Kerning(face, GlyphID(g), GlyphID(g+1))
			b := Kerning(face, GlyphID(g), GlyphID(g+1))
			if a != b {
				t.Fatalf("kerning %d,%d: reused shaper %d, pooled %d", g, g+1, a, b)
			}
		}
		if in, err := face.Instance(Variation{MakeTag("wght"), 700}); err == nil {
			in.Variations()
			in.HMetrics(1)
			in.Kerning(1, 2)
		}
		for _, ni := range face.NamedInstances() {
			if _, _, err := face.InstanceNamed(ni.Name); err != nil {
				continue
			}
		}
	})
}

func BenchmarkKerning(b *testing.B) {
	f := mustParse(b, fonttest.TrueType())
	s := NewShaper()
	s.Kerning(f, 1, 2)
	b.ReportAllocs()
	for b.Loop() {
		s.Kerning(f, 1, 2)
	}
}

func BenchmarkGlyphBounds(b *testing.B) {
	f := mustParse(b, fonttest.TrueType())
	b.ReportAllocs()
	for b.Loop() {
		f.GlyphBounds(1)
	}
}

func BenchmarkProperties(b *testing.B) {
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		for r := rune(0x600); r < 0x700; r++ {
			if JoiningTypeOf(r) == JoiningDual {
				n++
			}
			if IsEastAsianWide(r) || IsSyllableScript(r) {
				n++
			}
		}
	}
	_ = n
}
