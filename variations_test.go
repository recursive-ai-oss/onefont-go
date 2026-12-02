package onefont

import (
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"recursiveai.org/go/onefont/internal/fonttest"
	"recursiveai.org/go/onefont/internal/varstore"
)

func wght(v float32) Variation { return Variation{MakeTag("wght"), v} }

func mustInstance(t testing.TB, f *Face, vars ...Variation) *Instance {
	t.Helper()
	in, err := f.Instance(vars...)
	if err != nil {
		t.Fatalf("Instance: %v", err)
	}
	return in
}

func TestAxesAndNormalize(t *testing.T) {
	f := mustParse(t, fonttest.VariableTrueType(true))
	ax := f.Axes()
	want := []Axis{{Tag: MakeTag("wght"), Min: 100, Default: 400, Max: 900, NameID: 256, Name: "Weight"}}
	if !reflect.DeepEqual(ax, want) {
		t.Errorf("Axes = %+v", ax)
	}
	ni := f.NamedInstances()
	if len(ni) != 1 || ni[0].Name != "Bold" || !reflect.DeepEqual(ni[0].Coords, []float32{700}) {
		t.Errorf("NamedInstances = %+v", ni)
	}
	// avar maps 0.5 to 0.75 and leaves the negative side on the identity.
	for _, c := range []struct {
		v    float32
		want int16
	}{{400, 0}, {650, 12288}, {900, 16384}, {1500, 16384}, {100, -16384}, {50, -16384}, {250, -8192}, {float32(math.NaN()), 0}, {float32(math.Inf(1)), 16384}} {
		got, err := f.Normalize(wght(c.v))
		if err != nil || len(got) != 1 || got[0] != c.want {
			t.Errorf("Normalize(wght=%v) = %v, %v; want %d", c.v, got, err, c.want)
		}
	}
	if got, _ := f.Normalize(Variation{MakeTag("slnt"), 5}); got[0] != 0 {
		t.Errorf("unknown axis changed the instance: %v", got)
	}
	if got, _ := f.Normalize(wght(900), wght(100)); got[0] != -16384 {
		t.Errorf("last repeated tag should win: %v", got)
	}
	plain := mustParse(t, fonttest.TrueType())
	if plain.IsVariable() || plain.Axes() != nil || plain.NamedInstances() != nil {
		t.Error("a font without fvar has no axes")
	}
	if c, _ := plain.Normalize(wght(700)); c != nil {
		t.Errorf("Normalize on a static font = %v", c)
	}
}

func TestGvarInstanceOutlines(t *testing.T) {
	f := mustParse(t, fonttest.VariableTrueType(false))
	sq := func(x0, x1, y1 float32) []PathSegment {
		return []PathSegment{seg(PathMove, x0, 0), seg(PathLine, x1, 0), seg(PathLine, x1, y1), seg(PathLine, x0, y1), seg(PathClose)}
	}
	cases := []struct {
		name string
		v    float32
		g    GlyphID
		want []PathSegment
	}{
		// Points 0 and 2 move by (-10,0) and (60,100); point 1 and 3 are inferred
		// from them: x follows the nearer touched point, y likewise.
		{"900", 900, 1, sq(-10, 560, 800)},
		// 650 is coordinate 0.75 after avar: three quarters of the deltas.
		{"650", 650, 1, sq(-7.5, 545, 775)},
		{"100", 100, 1, sq(-20, 480, 700)},
		{"default", 400, 1, sq(0, 500, 700)},
		// The composite's first component moves by (5,7) and its child varies too.
		{"composite 900", 900, 4, []PathSegment{seg(PathMove, 95, 207), seg(PathLine, 665, 207), seg(PathLine, 665, 1007),
			seg(PathLine, 95, 1007), seg(PathClose), seg(PathMove, 0, 0), seg(PathQuad, 125, 250, 250, 0), seg(PathClose)}},
	}
	for _, c := range cases {
		in := mustInstance(t, f, wght(c.v))
		p, err := in.GlyphPath(c.g)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !reflect.DeepEqual(p.Segments, c.want) {
			t.Errorf("%s\n got %v\nwant %v", c.name, p.Segments, c.want)
		}
	}
	// The default instance equals the face.
	def := mustInstance(t, f)
	for g := range GlyphID(f.NumGlyphs()) {
		a, _ := f.GlyphPath(g)
		b, _ := def.GlyphPath(g)
		if !reflect.DeepEqual(a, b) {
			t.Errorf("glyph %d: default instance differs from the face", g)
		}
	}
}

func TestAdvancesAndMetrics(t *testing.T) {
	noHvar := mustParse(t, fonttest.VariableTrueType(false))
	hvar := mustParse(t, fonttest.VariableTrueType(true))
	// Without HVAR the advance follows gvar's phantom points: glyph 1 widens by 50 at wght 900.
	for _, c := range []struct {
		v    float32
		want int32
	}{{400, 600}, {900, 650}, {650, 638}, {100, 600}} { // 650 is 600 + 37.5, rounded
		if got := mustInstance(t, noHvar, wght(c.v)).Advance(1); got != c.want {
			t.Errorf("gvar advance at %v = %d, want %d", c.v, got, c.want)
		}
	}
	// HVAR wins when present: +100 at wght 900.
	in := mustInstance(t, hvar, wght(900))
	if got := in.Advance(1); got != 700 {
		t.Errorf("HVAR advance = %d, want 700", got)
	}
	if got := in.Advance(2); got != 610 {
		t.Errorf("unchanged advance = %d", got)
	}
	m := in.Metrics()
	base := hvar.Metrics()
	if m.Ascender != base.Ascender+30 || m.XHeight != base.XHeight+20 || m.CapHeight != base.CapHeight || m.Weight != base.Weight {
		t.Errorf("MVAR metrics: %+v vs %+v", m, base)
	}
	if m := mustInstance(t, hvar, wght(650)).Metrics(); m.Ascender != base.Ascender+23 || m.XHeight != base.XHeight+15 {
		t.Errorf("interpolated MVAR: ascender %d x-height %d", m.Ascender, m.XHeight)
	}
	if mustInstance(t, hvar).Metrics() != base {
		t.Error("default instance metrics differ")
	}
}

func TestCFF2Instances(t *testing.T) {
	f := mustParse(t, fonttest.CFF2())
	if f.OutlineFormat() != OutlineCFF2 || !f.IsVariable() {
		t.Fatalf("format %v", f.OutlineFormat())
	}
	line := func(x0, y0, dx, dy float32) []PathSegment {
		return []PathSegment{seg(PathMove, x0, y0), seg(PathLine, x0+dx, y0), seg(PathLine, x0+dx, y0+dy), seg(PathClose)}
	}
	for _, c := range []struct {
		v    float32
		g    GlyphID
		want []PathSegment
	}{
		{400, 1, line(100, 200, 300, 400)},
		{900, 1, line(150, 100, 400, 400)},
		{650, 1, line(125, 150, 350, 400)}, // wght 650 is coordinate 0.5 without avar
		{100, 1, line(100, 200, 300, 400)}, // region 0 has no weight below the default
		// vsindex 1 blends over the region that peaks at wght 100.
		{100, 2, []PathSegment{seg(PathMove, 150, 100), seg(PathLine, 160, 100), seg(PathLine, 160, 110), seg(PathClose)}},
		{900, 2, []PathSegment{seg(PathMove, 100, 200), seg(PathLine, 110, 200), seg(PathLine, 110, 210), seg(PathClose)}},
	} {
		p, err := mustInstance(t, f, wght(c.v)).GlyphPath(c.g)
		if err != nil || !reflect.DeepEqual(p.Segments, c.want) {
			t.Errorf("glyph %d at %v: %v\n got %v\nwant %v", c.g, c.v, err, p.Segments, c.want)
		}
	}
	// The face itself draws the default design, blends included.
	p, err := f.GlyphPath(1)
	if err != nil || !reflect.DeepEqual(p.Segments, line(100, 200, 300, 400)) {
		t.Errorf("default CFF2 outline: %v %v", err, p.Segments)
	}
}

func TestCFF2Limits(t *testing.T) {
	cs := fonttest.CharString
	run := func(main []byte, g, l [][]byte) error {
		f := mustParse(t, fonttest.CustomCFF2([][]byte{nil, main}, g, l))
		in := mustInstance(t, f, wght(900))
		return in.Outline(1, &Path{})
	}
	// Blend asks for more operands than the stack holds, or for a negative count.
	for name, code := range map[string][]byte{
		"blend short":      cs(1, 2, 5, fonttest.OpBlend),
		"blend negative":   cs(1, 2, -3, fonttest.OpBlend),
		"blend huge":       cs(300, fonttest.OpBlend),
		"vsindex range":    cs(7, fonttest.OpVsindex),
		"vsindex negative": cs(-1, fonttest.OpVsindex),
		"return at top":    cs(fonttest.OpReturn),
	} {
		if err := run(code, nil, nil); !errors.Is(err, ErrInvalidFont) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// 15 nested levels of three calls each: bounded by the work budget.
	var subs [][]byte
	for i := range 15 {
		n := i + 1 - 107
		subs = append(subs, cs(n, fonttest.OpCallsubr, n, fonttest.OpCallsubr, n, fonttest.OpCallsubr, fonttest.OpReturn))
	}
	subs[14] = cs(1, 2, fonttest.OpRmoveto, fonttest.OpReturn)
	start := time.Now()
	if err := run(cs(-107, fonttest.OpCallsubr), nil, subs); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("work budget: %v", err)
	}
	// A subroutine that calls itself, and a chain deeper than the call limit.
	if err := run(cs(-107, fonttest.OpCallsubr), nil, [][]byte{cs(-107, fonttest.OpCallsubr)}); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("self call: %v", err)
	}
	var chain [][]byte
	for i := range 40 {
		chain = append(chain, cs(i+1-107, fonttest.OpCallsubr))
	}
	if err := run(cs(-107, fonttest.OpCallsubr), nil, chain); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("deep chain: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Error("nesting tests took too long")
	}
	// A blend whose deltas are 500 operands: deltas cannot exceed the 513 stack.
	var big []any
	for range 600 {
		big = append(big, 1)
	}
	if err := run(cs(big...), nil, nil); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("stack overflow: %v", err)
	}
}

func TestGvarLimitsAndDamage(t *testing.T) {
	good := fonttest.VariableTrueType(false)
	f := mustParse(t, good)
	g := f.Table(MakeTag("gvar"))
	damage := func(fn func(b []byte)) *Face {
		b := append([]byte(nil), good...)
		for _, r := range f.dir {
			if r.tag == MakeTag("gvar") {
				fn(b[r.off : r.off+r.len])
			}
		}
		return mustParse(t, b)
	}
	// Axis count that disagrees with fvar fails at Instance.
	bad := damage(func(b []byte) { b[5] = 3 })
	if _, err := bad.Instance(wght(900)); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("axis count mismatch: %v", err)
	}
	// Every single-byte corruption of the gvar glyph data either draws or fails cleanly.
	for i := range g {
		for _, v := range []byte{0, 0xFF, 0x80} {
			face := damage(func(b []byte) { b[i] = v })
			in, err := face.Instance(wght(900))
			if err != nil {
				continue
			}
			for gid := range GlyphID(face.NumGlyphs()) {
				var p Path
				if err := in.Outline(gid, &p); err != nil && !errors.Is(err, ErrInvalidFont) {
					t.Fatalf("byte %d=%#x glyph %d: %v", i, v, gid, err)
				}
				in.Advance(gid)
			}
		}
	}
}

func TestIUP(t *testing.T) {
	// One contour of five points along x; points 0 and 3 are touched.
	orig := []float32{0, 10, 20, 40, 50}
	d := []float32{4, 0, 0, 10, 0}
	touched := []bool{true, false, false, true, false}
	iupContour(orig, d, touched, 0, 4)
	// Points 1 and 2 lie between 0 and 40: linear. Point 4 lies beyond point 3 and
	// wraps toward point 0 (coordinates 40 and 0, so 50 takes the delta of 40).
	want := []float32{4, 5.5, 7, 10, 10}
	if !reflect.DeepEqual(d, want) {
		t.Errorf("IUP = %v, want %v", d, want)
	}
	// A single touched point moves the whole contour with it.
	d = []float32{0, 7, 0}
	iupContour([]float32{1, 2, 3}, d, []bool{false, true, false}, 0, 2)
	if !reflect.DeepEqual(d, []float32{7, 7, 7}) {
		t.Errorf("single touched point: %v", d)
	}
}

func TestVarstore(t *testing.T) {
	store := fonttest.VarStore(2,
		[]fonttest.Region{{{0, 1, 1}, {0, 0, 0}}, {{-1, -1, 0}, {0, 0.5, 1}}},
		fonttest.VarSet{Regions: []int{0, 1}, Rows: [][]int{{100, 40}, {-8, 8}}})
	s, err := varstore.Parse(store)
	if err != nil {
		t.Fatal(err)
	}
	half := int16(8192)
	for _, c := range []struct {
		coords []int16
		inner  int
		want   float64
	}{
		{nil, 0, 0}, {[]int16{16384}, 0, 100}, {[]int16{half}, 0, 50},
		{[]int16{-16384, half}, 0, 40}, {[]int16{-16384, 4096}, 0, 20},
		{[]int16{16384}, 1, -8}, {[]int16{16384}, 9, 0},
	} {
		if got := s.Delta(0, c.inner, c.coords); got != c.want {
			t.Errorf("Delta(%v, %d) = %v, want %v", c.coords, c.inner, got, c.want)
		}
	}
	if got := s.Scalars(0, []int16{half}, nil); !reflect.DeepEqual(got, []float64{0.5, 0}) {
		t.Errorf("Scalars = %v", got)
	}
	if s.Delta(5, 0, nil) != 0 || s.NumSets() != 1 || s.NumRegions(0) != 2 || s.AxisCount() != 2 {
		t.Error("store accessors")
	}
	m, err := varstore.ParseIndexMap(fonttest.IndexMap(3, [][2]int{{0, 1}, {0, 5}, {1, 2}}))
	if err != nil {
		t.Fatal(err)
	}
	for i, w := range [][2]int{{0, 1}, {0, 5}, {1, 2}, {1, 2}, {0, 0}} {
		o, in := m.Lookup(i)
		if i == 4 {
			o, in = m.Lookup(-1)
		}
		if o != w[0] || in != w[1] {
			t.Errorf("Lookup(%d) = %d, %d; want %v", i, o, in, w)
		}
	}
	for n := range len(store) {
		if _, err := varstore.Parse(store[:n]); err == nil && n < 20 {
			t.Errorf("truncated store (%d bytes) parsed", n)
		}
	}
}

func TestContourPoint(t *testing.T) {
	f := mustParse(t, fonttest.VariableTrueType(false))
	// Glyph 1 is a 500 by 700 square; its third point is the far corner.
	if x, y, ok := f.ContourPoint(1, 2); !ok || x != 500 || y != 700 {
		t.Errorf("default point 2 = %d, %d, %v", x, y, ok)
	}
	// At wght 900 point 2 moves by (60, 100).
	in := mustInstance(t, f, wght(900))
	if x, y, ok := in.ContourPoint(1, 2); !ok || x != 560 || y != 800 {
		t.Errorf("instance point 2 = %d, %d, %v", x, y, ok)
	}
	// A composite counts its components' points after placement: glyph 4 is the
	// square shifted by (100,200), then the curve glyph.
	if x, y, ok := f.ContourPoint(4, 4); !ok || x != 0 || y != 0 {
		t.Errorf("composite point 4 = %d, %d, %v", x, y, ok)
	}
	for _, c := range []struct {
		g GlyphID
		n int
	}{{1, 4}, {1, -1}, {99, 0}} {
		if _, _, ok := f.ContourPoint(c.g, c.n); ok {
			t.Errorf("point %d of glyph %d should not exist", c.n, c.g)
		}
	}
	if _, _, ok := mustParse(t, fonttest.CFF()).ContourPoint(1, 0); ok {
		t.Error("a CFF glyph has no contour points")
	}
}
