package onefont

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

func colorFont(t testing.TB, base []byte, colr fonttest.COLRSpec, palettes [][][4]byte, types []int) *Face {
	t.Helper()
	ts := []fonttest.Table{{Tag: "COLR", Data: fonttest.COLR(colr)}}
	if palettes != nil {
		ts = append(ts, fonttest.Table{Tag: "CPAL", Data: fonttest.CPAL(palettes, types)})
	}
	return mustParse(t, fonttest.With(base, ts...))
}

func TestPalettes(t *testing.T) {
	f := colorFont(t, fonttest.TrueType(), fonttest.COLRSpec{}, [][][4]byte{
		{{255, 0, 0, 255}, {0, 128, 0, 200}},
		{{1, 2, 3, 4}, {5, 6, 7, 8}},
	}, []int{1, 2})
	if f.NumPalettes() != 2 {
		t.Fatalf("NumPalettes = %d", f.NumPalettes())
	}
	got, err := f.AppendPalette(nil, 1)
	if err != nil || !reflect.DeepEqual(got, []Color{{1, 2, 3, 4}, {5, 6, 7, 8}}) {
		t.Errorf("palette 1 = %v, %v", got, err)
	}
	if c, ok := f.PaletteColor(0, 1); !ok || c != (Color{0, 128, 0, 200}) {
		t.Errorf("PaletteColor(0,1) = %v %v", c, ok)
	}
	if _, ok := f.PaletteColor(0, ForegroundColor); ok {
		t.Error("foreground index is not a palette entry")
	}
	if _, err := f.AppendPalette(nil, 2); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("palette 2: %v", err)
	}
	if f.PaletteFlags(0) != PaletteLight || f.PaletteFlags(1) != PaletteDark {
		t.Errorf("flags = %v %v", f.PaletteFlags(0), f.PaletteFlags(1))
	}
	plain := mustParse(t, fonttest.TrueType())
	if plain.NumPalettes() != 0 || plain.Colors() != nil {
		t.Error("a face without CPAL and COLR has neither")
	}
	// A palette that runs past the colour records is an error, not a panic.
	bad := fonttest.CPAL([][][4]byte{{{1, 2, 3, 4}}}, nil)
	bad[6], bad[7] = 0, 0 // numColorRecords = 0
	if f := mustParse(t, fonttest.With(fonttest.TrueType(), fonttest.Table{Tag: "CPAL", Data: bad})); f.NumPalettes() != 0 {
		t.Error("damaged CPAL should read as absent")
	}
}

func TestColrV0Layers(t *testing.T) {
	f := colorFont(t, fonttest.TrueType(), fonttest.COLRSpec{V0: []fonttest.V0Base{
		{Glyph: 1, Layers: [][2]int{{2, 0}, {3, 0xFFFF}}},
		{Glyph: 3, Layers: [][2]int{{4, 1}}},
	}}, nil, nil)
	c := f.Colors()
	if c == nil || c.Version() != 0 {
		t.Fatalf("Colors = %v", c)
	}
	got, ok := c.AppendLayers(nil, 1)
	if !ok || !reflect.DeepEqual(got, []ColorLayer{{2, 0}, {3, ForegroundColor}}) {
		t.Errorf("layers of 1 = %v %v", got, ok)
	}
	if _, ok := c.AppendLayers(nil, 2); ok || c.HasLayers(2) || !c.HasLayers(3) {
		t.Error("glyph 2 has no layers, glyph 3 has")
	}
	if f.ColorFormats(1) != ColorLayers || f.ColorFormats(2) != 0 {
		t.Errorf("formats = %v %v", f.ColorFormats(1), f.ColorFormats(2))
	}
	if !f.HasColorGlyphs() {
		t.Error("HasColorGlyphs")
	}
	// A layer run past the layer records reads as no record.
	spec := fonttest.COLR(fonttest.COLRSpec{V0: []fonttest.V0Base{{Glyph: 1, Layers: [][2]int{{2, 0}}}}})
	spec[17] = 9 // numLayers of the record
	g := mustParse(t, fonttest.With(fonttest.TrueType(), fonttest.Table{Tag: "COLR", Data: spec}))
	if _, ok := g.Colors().AppendLayers(nil, 1); ok {
		t.Error("an overlong layer run should be refused")
	}
}

// solid, glyph and friends build the paints the tests walk.
func solid(pal, alpha int) *fonttest.Paint {
	return fonttest.NewPaint(2, fonttest.B16(pal), fonttest.B16(alpha))
}

func glyphPaint(g int, child *fonttest.Paint) *fonttest.Paint {
	return fonttest.NewPaint(10, fonttest.Child24(child), fonttest.B16(g))
}

func TestColrV1Formats(t *testing.T) {
	line := fonttest.ColorLine(2, false, []int{0, 0, 16384}, []int{8192, 1, 8192}, []int{16384, 2, 16384})
	affine := fonttest.Affine2x3([6]int{2 << 16, 0, 0, 3 << 16, 10 << 16, 20 << 16}, -1)
	paints := map[string]*fonttest.Paint{
		"solid":     solid(3, 8192),
		"linear":    fonttest.NewPaint(4, fonttest.Blob24(line), fonttest.B16(1), fonttest.B16(2), fonttest.B16(3), fonttest.B16(4), fonttest.B16(5), fonttest.B16(-6)),
		"radial":    fonttest.NewPaint(6, fonttest.Blob24(line), fonttest.B16(1), fonttest.B16(2), fonttest.B16(30), fonttest.B16(4), fonttest.B16(5), fonttest.B16(60)),
		"sweep":     fonttest.NewPaint(8, fonttest.Blob24(line), fonttest.B16(7), fonttest.B16(8), fonttest.B16(0), fonttest.B16(8192)),
		"transform": fonttest.NewPaint(12, fonttest.Child24(solid(0, 16384)), fonttest.Blob32(affine)),
		"translate": fonttest.NewPaint(14, fonttest.Child24(solid(0, 16384)), fonttest.B16(-5), fonttest.B16(9)),
		"scale":     fonttest.NewPaint(16, fonttest.Child24(solid(0, 16384)), fonttest.B16(32768), fonttest.B16(8192)), // 2.0 wraps: F2Dot14 -2? see below
		"scaleC":    fonttest.NewPaint(18, fonttest.Child24(solid(0, 16384)), fonttest.B16(8192), fonttest.B16(8192), fonttest.B16(100), fonttest.B16(200)),
		"scaleU":    fonttest.NewPaint(20, fonttest.Child24(solid(0, 16384)), fonttest.B16(8192)),
		"scaleUC":   fonttest.NewPaint(22, fonttest.Child24(solid(0, 16384)), fonttest.B16(8192), fonttest.B16(100), fonttest.B16(200)),
		"rotate":    fonttest.NewPaint(24, fonttest.Child24(solid(0, 16384)), fonttest.B16(8192)), // 0.5 half turns = 90 degrees
		"rotateC":   fonttest.NewPaint(26, fonttest.Child24(solid(0, 16384)), fonttest.B16(8192), fonttest.B16(100), fonttest.B16(0)),
		"skew":      fonttest.NewPaint(28, fonttest.Child24(solid(0, 16384)), fonttest.B16(4096), fonttest.B16(0)), // 45 degrees
		"skewC":     fonttest.NewPaint(30, fonttest.Child24(solid(0, 16384)), fonttest.B16(0), fonttest.B16(4096), fonttest.B16(10), fonttest.B16(20)),
		"glyph":     glyphPaint(5, solid(1, 16384)),
		"colrGlyph": fonttest.NewPaint(11, fonttest.B16(9)),
		"composite": fonttest.NewPaint(32, fonttest.Child24(solid(1, 16384)), fonttest.B8(int(CompositeMultiply)), fonttest.Child24(solid(2, 16384))),
		"layers":    fonttest.NewPaint(1, fonttest.B8(2), fonttest.B32(0)),
	}
	names := []string{"solid", "linear", "radial", "sweep", "transform", "translate", "scale", "scaleC", "scaleU", "scaleUC", "rotate", "rotateC", "skew", "skewC", "glyph", "colrGlyph", "composite", "layers"}
	var base []fonttest.BasePaint
	for i, n := range names {
		base = append(base, fonttest.BasePaint{Glyph: i + 1, Paint: paints[n]})
	}
	f := colorFont(t, fonttest.TrueType(), fonttest.COLRSpec{V1: base, Layers: []*fonttest.Paint{solid(0, 16384), solid(1, 16384)}}, nil, nil)
	c := f.Colors()
	get := func(name string) Paint {
		t.Helper()
		for i, n := range names {
			if n == name {
				ref, ok := c.Root(GlyphID(i + 1))
				if !ok {
					t.Fatalf("%s: no root", name)
				}
				p, err := c.Paint(ref)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				return p
			}
		}
		t.Fatalf("no paint %s", name)
		return Paint{}
	}
	near := func(what string, got, want float32) {
		t.Helper()
		if math.Abs(float64(got-want)) > 1e-5 {
			t.Errorf("%s = %v, want %v", what, got, want)
		}
	}
	if p := get("solid"); p.Kind != PaintSolid || p.PaletteIndex != 3 || p.Alpha != 0.5 {
		t.Errorf("solid = %+v", p)
	}
	lin := get("linear")
	if lin.Kind != PaintLinearGradient || lin.Extend != ExtendReflect || lin.NumStops != 3 ||
		lin.X0 != 1 || lin.Y0 != 2 || lin.X1 != 3 || lin.Y1 != 4 || lin.X2 != 5 || lin.Y2 != -6 {
		t.Errorf("linear = %+v", lin)
	}
	stops := c.AppendStops(nil, &lin)
	if !reflect.DeepEqual(stops, []ColorStop{{0, 0, 1}, {0.5, 1, 0.5}, {1, 2, 1}}) {
		t.Errorf("stops = %v", stops)
	}
	if r := get("radial"); r.Kind != PaintRadialGradient || r.X0 != 1 || r.Y0 != 2 || r.R0 != 30 || r.X1 != 4 || r.Y1 != 5 || r.R1 != 60 {
		t.Errorf("radial = %+v", r)
	}
	if s := get("sweep"); s.Kind != PaintSweepGradient || s.X0 != 7 || s.Y0 != 8 || s.StartAngle != 0 || s.EndAngle != 90 {
		t.Errorf("sweep = %+v", s)
	}
	if m := get("transform").Matrix; m != (Affine{2, 0, 0, 3, 10, 20}) {
		t.Errorf("transform = %+v", m)
	}
	if m := get("translate").Matrix; m != (Affine{1, 0, 0, 1, -5, 9}) {
		t.Errorf("translate = %+v", m)
	}
	// F2Dot14 0x8000 is -2: scale(-2, 0.5).
	if m := get("scale").Matrix; m != (Affine{-2, 0, 0, 0.5, 0, 0}) {
		t.Errorf("scale = %+v", m)
	}
	// Scale by 0.5 about (100,200): the centre stays put.
	if m := get("scaleC").Matrix; m != (Affine{0.5, 0, 0, 0.5, 50, 100}) {
		t.Errorf("scaleC = %+v", m)
	}
	if m := get("scaleU").Matrix; m != (Affine{0.5, 0, 0, 0.5, 0, 0}) {
		t.Errorf("scaleU = %+v", m)
	}
	if m := get("scaleUC").Matrix; m != (Affine{0.5, 0, 0, 0.5, 50, 100}) {
		t.Errorf("scaleUC = %+v", m)
	}
	// 90 degrees counter-clockwise: (1,0) goes to (0,1).
	rot := get("rotate").Matrix
	near("rotate A", rot.A, 0)
	near("rotate B", rot.B, 1)
	near("rotate C", rot.C, -1)
	near("rotate D", rot.D, 0)
	// About (100,0): the centre is a fixed point.
	rc := get("rotateC").Matrix
	x, y := rc.Apply(100, 0)
	near("rotateC x", x, 100)
	near("rotateC y", y, 0)
	x, y = rc.Apply(101, 0)
	near("rotateC x1", x, 100)
	near("rotateC y1", y, 1)
	// Skew of 45 degrees along x: the top moves left.
	sk := get("skew").Matrix
	near("skew C", sk.C, -1)
	near("skew B", sk.B, 0)
	skc := get("skewC").Matrix // y skew 45 degrees about (10,20)
	near("skewC B", skc.B, 1)
	x, y = skc.Apply(10, 20)
	near("skewC fixed x", x, 10)
	near("skewC fixed y", y, 20)
	if g := get("glyph"); g.Kind != PaintGlyph || g.Glyph != 5 || g.Child.IsZero() {
		t.Errorf("glyph = %+v", g)
	}
	if g := get("colrGlyph"); g.Kind != PaintColrGlyph || g.Glyph != 9 {
		t.Errorf("colrGlyph = %+v", g)
	}
	if p := get("composite"); p.Kind != PaintComposite || p.Mode != CompositeMultiply || p.Source.IsZero() || p.Backdrop.IsZero() {
		t.Errorf("composite = %+v", p)
	}
	if p := get("layers"); p.Kind != PaintColrLayers || p.NumLayers != 2 || p.FirstLayer != 0 {
		t.Errorf("layers = %+v", p)
	}
	if _, err := c.Layer(2); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("layer 2: %v", err)
	}
	if f.ColorFormats(1) != ColorPaint {
		t.Errorf("ColorFormats = %v", f.ColorFormats(1))
	}
}

func TestColrWalk(t *testing.T) {
	// Glyph 1: layers [ glyph(5, solid), composite(src: glyph 6 solid, backdrop: colrGlyph 2) ].
	// Glyph 2: transform(translate) of solid.
	f := colorFont(t, fonttest.TrueType(), fonttest.COLRSpec{
		V1: []fonttest.BasePaint{
			{Glyph: 1, Paint: fonttest.NewPaint(1, fonttest.B8(2), fonttest.B32(0))},
			{Glyph: 2, Paint: fonttest.NewPaint(14, fonttest.Child24(solid(0, 16384)), fonttest.B16(1), fonttest.B16(2))},
		},
		Layers: []*fonttest.Paint{
			glyphPaint(5, solid(1, 16384)),
			fonttest.NewPaint(32, fonttest.Child24(glyphPaint(6, solid(2, 16384))), fonttest.B8(3), fonttest.Child24(fonttest.NewPaint(11, fonttest.B16(2)))),
		},
		Clips: []fonttest.ClipSpec{{First: 1, Last: 2, MinX: -10, MinY: -20, MaxX: 30, MaxY: 40, VarBase: -1}},
	}, nil, nil)
	c := f.Colors()
	root, _ := c.Root(1)
	type visit struct {
		depth int
		kind  PaintKind
	}
	var got []visit
	if err := c.Walk(root, func(d int, p Paint) bool { got = append(got, visit{d, p.Kind}); return true }); err != nil {
		t.Fatal(err)
	}
	want := []visit{
		{0, PaintColrLayers},
		{1, PaintGlyph}, {2, PaintSolid},
		{1, PaintComposite},
		{2, PaintColrGlyph}, {3, PaintTransform}, {4, PaintSolid}, // backdrop first
		{2, PaintGlyph}, {3, PaintSolid},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("walk = %v\nwant   %v", got, want)
	}
	// Returning false skips the children of that node only.
	n := 0
	c.Walk(root, func(d int, p Paint) bool { n++; return p.Kind != PaintComposite })
	if n != 4 {
		t.Errorf("pruned walk visited %d nodes, want 4", n)
	}
	if b, ok := c.ClipBox(2); !ok || b != (Rect{-10, -20, 30, 40}) {
		t.Errorf("clip = %v %v", b, ok)
	}
	if _, ok := c.ClipBox(3); ok {
		t.Error("glyph 3 has no clip")
	}
	allocs := testing.AllocsPerRun(20, func() {
		c.Walk(root, func(int, Paint) bool { return true })
	})
	if allocs != 0 {
		t.Errorf("Walk allocates %v times", allocs)
	}
}

func TestColrWalkLimits(t *testing.T) {
	// A glyph whose paint refers to itself: the depth limit stops it.
	f := colorFont(t, fonttest.TrueType(), fonttest.COLRSpec{
		V1: []fonttest.BasePaint{{Glyph: 1, Paint: fonttest.NewPaint(11, fonttest.B16(1))}},
	}, nil, nil)
	c := f.Colors()
	root, _ := c.Root(1)
	if err := c.Walk(root, func(int, Paint) bool { return true }); !errors.Is(err, ErrLimit) {
		t.Errorf("self reference: %v", err)
	}
	// A graph that fans out 255 ways at each of 3 levels hits the node limit
	// long before it finishes (255^3 leaves).
	leaf := solid(0, 16384)
	layers := []*fonttest.Paint{leaf}
	l1 := fonttest.NewPaint(1, fonttest.B8(255), fonttest.B32(0))
	var all []*fonttest.Paint
	for range 255 {
		all = append(all, leaf)
	}
	_ = layers
	// Layer list: 255 copies of leaf, then 255 layer paints pointing at them
	// (index 0 each), then the root pointing at those.
	all = all[:0]
	for range 255 {
		all = append(all, leaf)
	}
	for range 255 {
		all = append(all, l1)
	}
	mid := fonttest.NewPaint(1, fonttest.B8(255), fonttest.B32(255))
	spec := fonttest.COLRSpec{V1: []fonttest.BasePaint{{Glyph: 1, Paint: mid}}, Layers: all}
	g := colorFont(t, fonttest.TrueType(), spec, nil, nil)
	gc := g.Colors()
	r2, _ := gc.Root(1)
	if err := gc.Walk(r2, func(int, Paint) bool { return true }); !errors.Is(err, ErrLimit) {
		t.Errorf("fan-out: %v", err)
	}
}

func TestColrVariable(t *testing.T) {
	// The store has one region (wght +1) and rows of deltas for each field.
	// Rows: 0 alpha (F2Dot14 units: +4096 = +0.25), 1 x0, 2 y0, 3 stop offset, 4 stop alpha,
	// 5 translate dx, 6 clip minX, 7 angle.
	rows := [][]int{{-4096}, {10}, {-20}, {0}, {0}, {0}, {0}, {2048}, {-8192}, {7}, {1}, {-5}, {0}, {0}, {0}, {4096}}
	store := fonttest.VarStore(1, []fonttest.Region{{{0, 1, 1}}}, fonttest.VarSet{Regions: []int{0}, Rows: rows})
	line := fonttest.ColorLine(0, true, []int{0, 0, 16384, 7}, []int{16384, 1, 16384, 0xFFFFFFFF})
	spec := fonttest.COLRSpec{
		V1: []fonttest.BasePaint{
			{Glyph: 1, Paint: fonttest.NewPaint(3, fonttest.B16(0), fonttest.B16(16384), fonttest.B32(0))},
			{Glyph: 2, Paint: fonttest.NewPaint(5, fonttest.Blob24(line), fonttest.B16(100), fonttest.B16(200), fonttest.B16(300), fonttest.B16(400), fonttest.B16(0), fonttest.B16(0), fonttest.B32(1))},
			{Glyph: 3, Paint: fonttest.NewPaint(15, fonttest.Child24(solid(0, 16384)), fonttest.B16(1), fonttest.B16(1), fonttest.B32(9))},
			{Glyph: 4, Paint: fonttest.NewPaint(25, fonttest.Child24(solid(0, 16384)), fonttest.B16(0), fonttest.B32(15))},
		},
		Clips: []fonttest.ClipSpec{{First: 1, Last: 1, MinX: 0, MinY: 0, MaxX: 100, MaxY: 100, VarBase: 11}},
		Store: store,
	}
	f := colorFont(t, fonttest.VariableTrueType(false), spec, nil, nil)
	def := f.Colors()
	bold := mustInstance(t, f, wght(900)).Colors()
	paintOf := func(c *Colors, g GlyphID) Paint {
		ref, _ := c.Root(g)
		p, err := c.Paint(ref)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := paintOf(def, 1); p.Alpha != 1 {
		t.Errorf("default alpha = %v", p.Alpha)
	}
	if p := paintOf(bold, 1); p.Alpha != 0.75 {
		t.Errorf("bold alpha = %v, want 0.75", p.Alpha)
	}
	lp := paintOf(bold, 2)
	if lp.X0 != 110 || lp.Y0 != 180 || lp.X1 != 300 || lp.Y1 != 400 {
		t.Errorf("bold linear = %+v", lp)
	}
	st := bold.AppendStops(nil, &lp)
	if len(st) != 2 || st[0].Offset != 0.125 || st[0].Alpha != 0.5 || st[1].Offset != 1 || st[1].Alpha != 1 {
		t.Errorf("bold stops = %v", st)
	}
	if m := paintOf(bold, 3).Matrix; m != (Affine{1, 0, 0, 1, 8, 2}) {
		t.Errorf("bold translate = %+v", m)
	}
	// 0.25 more half turns on 0: 45 degrees.
	m := paintOf(bold, 4).Matrix
	if math.Abs(float64(m.A)-math.Sqrt2/2) > 1e-6 || math.Abs(float64(m.B)-math.Sqrt2/2) > 1e-6 {
		t.Errorf("bold rotate = %+v", m)
	}
	if b, _ := bold.ClipBox(1); b.MinX != -5 || b.MaxX != 100 {
		t.Errorf("bold clip = %v", b)
	}
	if b, _ := def.ClipBox(1); b.MinX != 0 {
		t.Errorf("default clip = %v", b)
	}
}

func TestColrHostile(t *testing.T) {
	// Every prefix of a table that has all paint formats reads without panic.
	line := fonttest.ColorLine(1, true, []int{0, 0, 16384, 0}, []int{16384, 1, 16384, 0})
	var paints []fonttest.BasePaint
	for f := 1; f <= 32; f++ {
		var p *fonttest.Paint
		switch {
		case f == 1:
			p = fonttest.NewPaint(1, fonttest.B8(3), fonttest.B32(0xFFFFFF))
		case f <= 3:
			p = fonttest.NewPaint(f, fonttest.B16(0), fonttest.B16(1), fonttest.B32(0))
		case f <= 9:
			p = fonttest.NewPaint(f, fonttest.Blob24(line), fonttest.B32(1), fonttest.B32(2), fonttest.B32(3), fonttest.B32(4))
		default:
			p = fonttest.NewPaint(f, fonttest.Child24(solid(0, 1)), fonttest.B32(1), fonttest.B32(2), fonttest.B32(3), fonttest.B32(4))
		}
		paints = append(paints, fonttest.BasePaint{Glyph: f, Paint: p})
	}
	tbl := fonttest.COLR(fonttest.COLRSpec{V1: paints, Layers: []*fonttest.Paint{solid(0, 1)}})
	for n := 0; n <= len(tbl); n++ {
		face, err := Parse(fonttest.With(fonttest.TrueType(), fonttest.Table{Tag: "COLR", Data: tbl[:n]}))
		if err != nil {
			t.Fatal(err)
		}
		c := face.Colors()
		for g := 0; g < 40; g++ {
			c.AppendLayers(nil, GlyphID(g))
			c.ClipBox(GlyphID(g))
			if r, ok := c.Root(GlyphID(g)); ok {
				c.Walk(r, func(int, Paint) bool { return true })
				if p, err := c.Paint(r); err == nil {
					c.AppendStops(nil, &p)
				}
			}
		}
	}
}

func FuzzColors(f *testing.F) {
	line := fonttest.ColorLine(1, false, []int{0, 0, 16384})
	f.Add(fonttest.COLR(fonttest.COLRSpec{
		V0:    []fonttest.V0Base{{Glyph: 1, Layers: [][2]int{{2, 0}}}},
		V1:    []fonttest.BasePaint{{Glyph: 2, Paint: glyphPaint(3, fonttest.NewPaint(4, fonttest.Blob24(line), fonttest.B16(1), fonttest.B16(2), fonttest.B16(3), fonttest.B16(4), fonttest.B16(5), fonttest.B16(6)))}},
		Clips: []fonttest.ClipSpec{{First: 1, Last: 2, MinX: 1, MinY: 2, MaxX: 3, MaxY: 4, VarBase: -1}},
	}), fonttest.CPAL([][][4]byte{{{1, 2, 3, 4}}}, nil))
	f.Fuzz(func(t *testing.T, colr, cpal []byte) {
		face, err := Parse(fonttest.With(fonttest.TrueType(), fonttest.Table{Tag: "COLR", Data: colr}, fonttest.Table{Tag: "CPAL", Data: cpal}))
		if err != nil {
			return
		}
		face.AppendPalette(nil, 0)
		face.PaletteColor(0, 0)
		c := face.Colors()
		for g := GlyphID(0); g < 8; g++ {
			c.AppendLayers(nil, g)
			c.ClipBox(g)
			if r, ok := c.Root(g); ok {
				c.Walk(r, func(int, Paint) bool { return true })
			}
		}
	})
}
