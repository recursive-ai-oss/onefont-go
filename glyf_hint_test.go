package onefont

import (
	"errors"
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

func TestGlyphDescriptionSimpleAndComposite(t *testing.T) {
	f, err := Parse(fonttest.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	sq, err := f.GlyphDescription(fonttest.GlyphSquare)
	if err != nil {
		t.Fatal(err)
	}
	if sq.IsComposite() || len(sq.Points) != 4 || !reflect.DeepEqual(sq.Ends, []int{3}) || len(sq.Instructions) != 0 {
		t.Errorf("square: %+v", sq)
	}
	if sq.Points[2] != (GlyphPoint{500, 700, true}) {
		t.Errorf("square point 2 = %+v", sq.Points[2])
	}
	adv, lsb := f.HMetrics(fonttest.GlyphSquare)
	if sq.Phantom[0].X != -float32(lsb) || sq.Phantom[1].X != float32(adv)-float32(lsb) {
		t.Errorf("phantom origin/advance %v, %v for advance %d lsb %d", sq.Phantom[0], sq.Phantom[1], adv, lsb)
	}
	m := f.Metrics()
	if sq.Phantom[2].Y != float32(m.Ascender) || sq.Phantom[3].Y != float32(m.Descender) {
		t.Errorf("phantom top/bottom %v, %v", sq.Phantom[2], sq.Phantom[3])
	}

	// A composite: a square moved by (100, 200) and a half-scale curve.
	c, err := f.GlyphDescription(fonttest.GlyphComposite)
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsComposite() || len(c.Components) != 2 || len(c.Points) != 7 || !reflect.DeepEqual(c.Ends, []int{3, 6}) {
		t.Fatalf("composite: %+v", c)
	}
	c0, c1 := c.Components[0], c.Components[1]
	if c0.Glyph != 1 || c0.Arg1 != 100 || c0.Arg2 != 200 || c0.Flags&ComponentArgsAreXY == 0 ||
		c0.FirstPoint != 0 || c0.NumPoints != 4 || c0.XX != 1 || c0.YY != 1 || c0.XY != 0 || c0.YX != 0 {
		t.Errorf("component 0: %+v", c0)
	}
	if c1.Glyph != 2 || c1.FirstPoint != 4 || c1.NumPoints != 3 || c1.XX != 0.5 || c1.YY != 0.5 {
		t.Errorf("component 1: %+v", c1)
	}
	// The assembled points agree with ContourPoint, which the outline uses.
	for n, p := range c.Points {
		x, y, ok := f.ContourPoint(fonttest.GlyphComposite, n)
		if !ok || float32(x) != p.X || float32(y) != p.Y {
			t.Errorf("point %d = %v, ContourPoint (%d, %d, %v)", n, p, x, y, ok)
		}
	}
	// A point-matched component keeps its point numbers.
	mt, err := f.GlyphDescription(fonttest.GlyphMatched)
	if err != nil {
		t.Fatal(err)
	}
	if got := mt.Components[1]; got.Flags&ComponentArgsAreXY != 0 || got.Arg1 != 2 || got.Arg2 != 0 {
		t.Errorf("matched component: %+v", got)
	}
}

func TestGlyphDescriptionInstructionsAndTables(t *testing.T) {
	prog := []byte{0xB0, 0x01, 0x2F, 0x00} // PUSHB[0] 1; MDAP[1]; NPUSHB-free padding
	glyph := fonttest.SimpleGlyph([]int{2}, []fonttest.GlyphPoint{{X: 0, Y: 0, On: true}, {X: 100, Y: 0, On: true}, {X: 50, Y: 80, On: false}}, prog)
	base := fonttest.Custom([][]byte{nil, glyph}, fonttest.CmapSub{Plat: 3, Enc: 1, Data: fonttest.Raw.Cmap4(map[int]int{0x41: 1})})
	maxp := join(be16(1, 0), be16(2, 100, 20, 1, 4, 2, 10, 3, 1, 1, 0, 0, 0, 0, 0)) // version 1.0
	gasp := join(be16(1, 2), be16(8, 2), be16(0xFFFF, 3))
	data := replaceTables(t, base,
		fonttest.Table{Tag: "maxp", Data: maxp},
		fonttest.Table{Tag: "fpgm", Data: []byte{0x2C, 0x00}},
		fonttest.Table{Tag: "prep", Data: []byte{0xB0, 0x07}},
		fonttest.Table{Tag: "cvt ", Data: be16(0, 0xFFFF, 300)},
		fonttest.Table{Tag: "gasp", Data: gasp})
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	d, err := f.GlyphDescription(1)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Instructions, prog) {
		t.Errorf("instructions %x, want %x", d.Instructions, prog)
	}
	if len(d.Points) != 3 || d.Points[2].OnCurve {
		t.Errorf("points %+v", d.Points)
	}
	h := f.Hinting()
	if !reflect.DeepEqual(h.FontProgram, []byte{0x2C, 0x00}) || !reflect.DeepEqual(h.PrepProgram, []byte{0xB0, 0x07}) {
		t.Errorf("programs %x %x", h.FontProgram, h.PrepProgram)
	}
	if !reflect.DeepEqual(h.ControlValues, []int16{0, -1, 300}) {
		t.Errorf("cvt %v", h.ControlValues)
	}
	if want := []GaspRange{{8, 2}, {0xFFFF, 3}}; !reflect.DeepEqual(h.Gasp, want) {
		t.Errorf("gasp %v, want %v", h.Gasp, want)
	}
	if h.MaxProfile != (MaxProfile{MaxZones: 2, MaxTwilightPoints: 10, MaxStorage: 3, MaxFunctionDefs: 1, MaxInstructionDefs: 1, MaxStackElements: 0, MaxSizeOfInstructions: 0}) {
		t.Errorf("maxp %+v", h.MaxProfile)
	}
	var none HintingTables
	plain, _ := Parse(fonttest.TrueType())
	if got := plain.Hinting(); !reflect.DeepEqual(got, none) {
		t.Errorf("font without hinting tables: %+v", got)
	}
}

// replaceTables returns font with the extra tables in place of any of the
// same tags, and added when the font has none.
func replaceTables(t testing.TB, font []byte, extra ...fonttest.Table) []byte {
	f, err := Parse(font)
	if err != nil {
		t.Fatal(err)
	}
	var ts []fonttest.Table
	for _, k := range f.Tags() {
		replaced := false
		for _, e := range extra {
			replaced = replaced || e.Tag == k.String()
		}
		if !replaced {
			ts = append(ts, fonttest.Table{Tag: k.String(), Data: f.Table(k)})
		}
	}
	return fonttest.Assemble(0x00010000, append(ts, extra...))
}

func TestGlyphDescriptionErrors(t *testing.T) {
	f, err := Parse(fonttest.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.GlyphDescription(GlyphID(f.NumGlyphs())); !errors.Is(err, ErrGlyphID) {
		t.Errorf("past the last glyph: %v", err)
	}
	if _, err := f.GlyphDescription(fonttest.GlyphSelfRef); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("self-referencing composite: %v", err)
	}
	var nf *Face
	if _, err := nf.GlyphDescription(0); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil face: %v", err)
	}
	cff, err := Parse(fonttest.CFF())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cff.GlyphDescription(1); !errors.Is(err, ErrUnsupportedFormat) {
		t.Errorf("CFF face: %v", err)
	}
	// An empty glyph still has phantom points that follow its advance.
	e, err := f.GlyphDescription(0)
	if err != nil || len(e.Points) != 0 || e.Phantom[1].X-e.Phantom[0].X != float32(f.Advance(0)) {
		t.Errorf("empty glyph: %+v, %v", e, err)
	}
}
