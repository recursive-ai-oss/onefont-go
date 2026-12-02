package onefont

import (
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// exercise reads everything a Face offers. It is the body of the fuzz targets
// and of the kit-font sweep: nothing may panic and the answers must repeat.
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
		f.Kern(g, g)
	}
	n := min(f.NumGlyphs(), 64)
	for g := range n {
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
}

func addSeeds(f *testing.F) {
	f.Add(fonttest.TrueType())
	f.Add(fonttest.CFF())
	f.Add(fonttest.CFFCID())
	f.Add(fonttest.Collection(fonttest.TrueType(), fonttest.CFF()))
	if dir := os.Getenv("ONEFONT_KIT_DIR"); dir != "" {
		for _, pat := range []string{"fonts/hostile/*", "fonts/NotoSans-Subset-Regular.ttf", "fonts/NotoSansCJK-Subset.otf"} {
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

// TestKitFonts loads every font the kit holds, including its hostile
// derivatives, and exercises it. The kit's own suite checks the answers; this
// checks that nothing panics. Set ONEFONT_KIT_DIR to a kit checkout.
func TestKitFonts(t *testing.T) {
	dir := os.Getenv("ONEFONT_KIT_DIR")
	if dir == "" {
		t.Skip("ONEFONT_KIT_DIR not set")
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
