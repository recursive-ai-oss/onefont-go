package onefont

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// exercise reads everything a Face offers. It is the body of the fuzz targets
// and of the shared-font sweep: nothing may panic and the answers must repeat.
func exercise(t testing.TB, f *Face) {
	m1 := f.Metrics()
	if m1 != f.Metrics() {
		t.Fatal("Metrics not deterministic")
	}
	_ = f.Family() + f.Subfamily() + f.FullName() + f.PostScriptName()
	for range f.NameRecords() {
	}
	for _, r := range []rune{0, 'A', 0x20, 0xFF, 0x3042, 0xFFFF, 0x10000, 0x1F600, 0x10FFFF, -1, 0x110000} {
		g := f.GlyphIndex(r)
		if g != f.GlyphIndex(r) {
			t.Fatal("GlyphIndex not deterministic")
		}
		f.GlyphIndexVariation(r, 0xFE00)
		f.Advance(g)
		f.LegacyKern(g, g)
	}
	n := min(f.NumGlyphs(), 64)
	h1, h2 := f.Hinting(), f.Hinting()
	if !reflect.DeepEqual(h1, h2) {
		t.Fatal("Hinting not deterministic")
	}
	for g := range n {
		d1, de1 := f.GlyphDescription(GlyphID(g))
		d2, de2 := f.GlyphDescription(GlyphID(g))
		if (de1 == nil) != (de2 == nil) || de1 == nil && !reflect.DeepEqual(d1, d2) {
			t.Fatalf("glyph %d description not deterministic", g)
		}
		if de1 == nil {
			prev := -1
			for _, e := range d1.Ends {
				if e <= prev || e >= len(d1.Points) {
					t.Fatalf("glyph %d: contour ends %v for %d points", g, d1.Ends, len(d1.Points))
				}
				prev = e
			}
			for _, c := range d1.Components {
				if c.FirstPoint < 0 || c.NumPoints < 0 || c.FirstPoint+c.NumPoints > len(d1.Points) {
					t.Fatalf("glyph %d: component range %d+%d of %d points", g, c.FirstPoint, c.NumPoints, len(d1.Points))
				}
			}
		}
		f.HMetrics(GlyphID(g))
		var p1, p2 Path
		e1 := f.Outline(GlyphID(g), &p1)
		e2 := f.Outline(GlyphID(g), &p2)
		if (e1 == nil) != (e2 == nil) || len(p1.Segments) != len(p2.Segments) && e1 == nil {
			t.Fatalf("glyph %d outline not deterministic", g)
		}
	}
	f.Outline(GlyphID(f.NumGlyphs()), &Path{})
	for _, tag := range f.Tags() {
		_ = f.Table(tag)
	}
	exerciseVariations(t, f)
}

// exerciseVariations reads the face at the ends and middle of its axes.
func exerciseVariations(t testing.TB, f *Face) {
	f.Axes()
	f.NamedInstances()
	for _, pos := range []float32{-1e9, 0, 0.5, 1, 1e9} {
		var vars []Variation
		for _, a := range f.Axes() {
			v := a.Default + pos*(a.Max-a.Min)
			vars = append(vars, Variation{a.Tag, v})
		}
		in, err := f.Instance(vars...)
		if err != nil {
			continue
		}
		in.Metrics()
		for g := range min(f.NumGlyphs(), 32) {
			var p1, p2 Path
			e1 := in.Outline(GlyphID(g), &p1)
			e2 := in.Outline(GlyphID(g), &p2)
			if (e1 == nil) != (e2 == nil) || e1 == nil && !reflect.DeepEqual(p1.Segments, p2.Segments) {
				t.Fatalf("glyph %d at %v: outline not deterministic", g, pos)
			}
			in.HMetrics(GlyphID(g))
		}
	}
}

func addSeeds(f *testing.F) {
	f.Add(fonttest.TrueType())
	f.Add(fonttest.CFF())
	f.Add(fonttest.CFFCID())
	f.Add(fonttest.VariableTrueType(true))
	f.Add(fonttest.CFF2())
	f.Add(fonttest.Collection(fonttest.TrueType(), fonttest.CFF()))
	if dir := os.Getenv("ONEFONT_TEST_DATA"); dir != "" {
		for _, pat := range []string{"fonts/hostile/*", "fonts/NotoSans-Subset-Regular.ttf", "fonts/NotoSansCJK-Subset.otf", "fonts/*Variable*"} {
			m, _ := filepath.Glob(filepath.Join(dir, pat))
			for _, p := range m {
				if b, err := os.ReadFile(p); err == nil && len(b) < 200000 {
					f.Add(b)
				}
			}
		}
	}
}

// FuzzParse loads arbitrary bytes as a font and reads every table reader and
// outline from the faces it yields.
func FuzzParse(f *testing.F) {
	addSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		n, err := NumFaces(data)
		if err != nil {
			n = 1
		}
		for i := range min(n, 4) {
			face, err := Parse(data, WithFace(i))
			if err != nil {
				continue
			}
			exercise(t, face)
		}
	})
}

// FuzzGlyf puts arbitrary bytes into glyph slots of a valid TrueType font.
func FuzzGlyf(f *testing.F) {
	f.Add(square(), compositeOf(1, 2))
	f.Add(compositeOf(2), compositeOf(1))
	f.Fuzz(func(t *testing.T, a, b []byte) {
		face, err := Parse(fonttest.Custom([][]byte{nil, a, b, square()}))
		if err != nil {
			t.Fatal(err)
		}
		exercise(t, face)
	})
}

// FuzzCharstring puts arbitrary charstring, subroutine and global subroutine
// bytes into a valid CFF font.
func FuzzCharstring(f *testing.F) {
	cs := fonttest.CharString
	f.Add(cs(100, 0, fonttest.OpRmoveto, 50, fonttest.OpHlineto, -107, fonttest.OpCallsubr, fonttest.OpEndchar),
		cs(10, fonttest.OpHlineto, fonttest.OpReturn), cs(fonttest.OpReturn))
	f.Add(cs(1, 2, 3, 4, 5, 6, []byte{12, 35}, fonttest.OpEndchar), cs(), cs())
	f.Fuzz(func(t *testing.T, main, local, global []byte) {
		face, err := Parse(fonttest.CustomCFF([][]byte{nil, main}, [][]byte{global}, [][]byte{local}))
		if err != nil {
			t.Fatal(err)
		}
		exercise(t, face)
	})
}

// FuzzCmap puts an arbitrary subtable into a valid font as (3,1) and (0,5).
func FuzzCmap(f *testing.F) {
	f.Add(fonttest.Raw.Cmap4(map[int]int{0x41: 1, 0x100: 2}), []byte{0, 14, 0, 0, 0, 10, 0, 0, 0, 0})
	f.Add(fonttest.Raw.Cmap12(map[int]int{0x41: 1, 0x1F600: 2}), []byte{})
	f.Fuzz(func(t *testing.T, sub, uvs []byte) {
		face, err := Parse(fonttest.Custom([][]byte{nil, square()},
			fonttest.CmapSub{Plat: 3, Enc: 1, Data: sub}, fonttest.CmapSub{Plat: 0, Enc: 5, Data: uvs}))
		if err != nil {
			t.Fatal(err)
		}
		exercise(t, face)
	})
}

// TestSharedFonts loads every font the shared test data holds, including its hostile
// derivatives, and exercises it. The shared cases check the answers; this
// checks that nothing panics. Set ONEFONT_TEST_DATA to a checkout of the shared test data.
func TestSharedFonts(t *testing.T) {
	dir := os.Getenv("ONEFONT_TEST_DATA")
	if dir == "" {
		t.Skip("ONEFONT_TEST_DATA not set")
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "fonts", "*", "*"))
	more, _ := filepath.Glob(filepath.Join(dir, "fonts", "*"))
	for _, p := range append(paths, more...) {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		n, err := NumFaces(data)
		if err != nil {
			n = 1
		}
		for i := range min(n, 4) {
			if face, err := Parse(data, WithFace(i)); err == nil {
				exercise(t, face)
			}
		}
	}
}

// FuzzGvar replaces the gvar table of a variable font, and the glyphs it
// applies to, with arbitrary bytes.
func FuzzGvar(f *testing.F) {
	good := fonttest.VariableTrueType(true)
	face, _ := Parse(good)
	f.Add(face.Table(MakeTag("gvar")), square(), compositeOf(1, 1))
	f.Fuzz(func(t *testing.T, gvar, a, b []byte) {
		font := fonttest.With(fonttest.Custom([][]byte{nil, a, b, square()}),
			fonttest.Table{Tag: "fvar", Data: fonttest.Fvar([]fonttest.AxisDef{{Tag: "wght", Min: 100, Def: 400, Max: 900}})},
			fonttest.Table{Tag: "gvar", Data: gvar})
		fc, err := Parse(font)
		if err != nil {
			t.Fatal(err)
		}
		exercise(t, fc)
	})
}

// FuzzVarTables replaces HVAR, MVAR and avar of a variable font.
func FuzzVarTables(f *testing.F) {
	f.Add(fonttest.Hvar(fonttest.CFF2Store(), fonttest.IndexMap(2, [][2]int{{0, 0}, {0, 1}}), nil),
		fonttest.Mvar(fonttest.CFF2Store(), fonttest.MvarRecord{Tag: "hasc"}), fonttest.Avar([][2]float64{{-1, -1}, {0, 0}, {1, 1}}))
	f.Fuzz(func(t *testing.T, hvar, mvar, avar []byte) {
		font := fonttest.With(fonttest.VariableTrueType(false),
			fonttest.Table{Tag: "HVAR", Data: hvar}, fonttest.Table{Tag: "MVAR", Data: mvar}, fonttest.Table{Tag: "avar", Data: avar})
		fc, err := Parse(font)
		if err != nil {
			t.Fatal(err)
		}
		exercise(t, fc)
	})
}

// FuzzCFF2 puts arbitrary charstring, subroutine and global subroutine bytes
// into a CFF2 font and draws them at several instances.
func FuzzCFF2(f *testing.F) {
	cs := fonttest.CharString
	f.Add(fonttest.CFF2Glyphs()[1], cs(10, fonttest.OpHlineto, fonttest.OpReturn), cs(fonttest.OpReturn))
	f.Add(fonttest.CFF2Glyphs()[2], cs(), cs())
	f.Fuzz(func(t *testing.T, main, local, global []byte) {
		fc, err := Parse(fonttest.CustomCFF2([][]byte{nil, main}, [][]byte{global}, [][]byte{local}))
		if err != nil {
			t.Fatal(err)
		}
		exercise(t, fc)
	})
}

// FuzzUnwrapWebFont feeds arbitrary bytes to the WOFF and WOFF2 reader: it
// must not panic, must stay within the size limit, must give the same answer
// twice, and what it returns must be safe to parse.
func FuzzUnwrapWebFont(f *testing.F) {
	for _, name := range []string{"truetype.woff", "truetype.woff2", "truetype-untransformed.woff2", "cff.woff2", "cff2.woff", "collection.woff2", "bomb.woff2"} {
		if b, err := os.ReadFile(filepath.Join("testdata", "webfont", name)); err == nil {
			f.Add(b)
		}
	}
	const limit = 1 << 20
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := UnwrapWebFont(data, WithMaxFontSize(limit))
		if err != nil {
			return
		}
		if len(out) > limit {
			t.Fatalf("result of %d bytes passes the %d limit", len(out), limit)
		}
		again, err2 := UnwrapWebFont(data, WithMaxFontSize(limit))
		if err2 != nil || !bytes.Equal(out, again) {
			t.Fatal("two unwraps differ")
		}
		if face, err := Parse(out); err == nil {
			exercise(t, face)
		}
	})
}
