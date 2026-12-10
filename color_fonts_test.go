package onefont

import (
	"bytes"
	"errors"
	"os"
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// The two subsets of Noto Color Emoji in testdata/color: a COLR version 1 font
// with glyf outlines, and a CBDT font with no outline table at all. The
// expected numbers were read from the same files with a font dumper.

func loadColor(t testing.TB, name string) *Face {
	t.Helper()
	data, err := os.ReadFile("testdata/color/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return mustParse(t, data)
}

const (
	smile   = "\U0001F600"
	flagUS  = "\U0001F1FA\U0001F1F8"
	keycap  = "1\uFE0F\u20E3"
	family  = "\U0001F468\u200D\U0001F469\u200D\U0001F467"
	thumb   = "\U0001F44D\U0001F3FD"
	heart   = "\u2764\uFE0F"
	england = "\U0001F3F4\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F"
)

func TestNotoCOLRv1(t *testing.T) {
	f := loadColor(t, "NotoColorEmoji-COLRv1-subset.ttf")
	if !f.HasOutlines() || !f.HasColorGlyphs() {
		t.Fatal("COLR subset: outlines and colour glyphs expected")
	}
	c := f.Colors()
	if c == nil || c.Version() != 1 {
		t.Fatalf("Colors = %v", c)
	}
	grin := f.GlyphIndex('\U0001F600')
	if grin != 37 {
		t.Fatalf("glyph of U+1F600 = %d", grin)
	}
	if f.ColorFormats(grin) != ColorPaint {
		t.Errorf("formats = %v", f.ColorFormats(grin))
	}
	root, _ := c.Root(grin)
	n := 0
	var kinds [10]int
	if err := c.Walk(root, func(_ int, p Paint) bool { n++; kinds[p.Kind]++; return true }); err != nil {
		t.Fatal(err)
	}
	if n != 26 {
		t.Errorf("nodes of U+1F600 = %d, want 26", n)
	}
	for g, want := range map[GlyphID]int{42: 297, 8: 12, 24: 25, 14: 13, 39: 12, 43: 21} {
		r, ok := c.Root(g)
		if !ok {
			t.Errorf("glyph %d has no paint", g)
			continue
		}
		n := 0
		c.Walk(r, func(int, Paint) bool { n++; return true })
		if n != want {
			t.Errorf("glyph %d: %d nodes, want %d", g, n, want)
		}
	}
	if b, ok := c.ClipBox(grin); !ok || b != (Rect{64, -192, 1184, 896}) {
		t.Errorf("clip = %v %v", b, ok)
	}
	if f.NumPalettes() != 1 {
		t.Fatalf("palettes = %d", f.NumPalettes())
	}
	p, err := f.AppendPalette(nil, 0)
	if err != nil || len(p) != 71 || p[0] != (Color{0, 0, 0, 255}) || p[5] != (Color{0x00, 0xBF, 0xA5, 255}) {
		t.Errorf("palette: %d entries %v %v", len(p), p[:6], err)
	}
	// Sequences shape to one glyph in one cluster.
	for text, want := range map[string]GlyphID{smile: 37, flagUS: 42, keycap: 8, family: 24, thumb: 14, heart: 39, england: 43} {
		r, err := Shape(text, f)
		if err != nil || !reflect.DeepEqual(r.Glyphs, []GlyphID{want}) || !reflect.DeepEqual(r.Clusters, []int{0}) {
			t.Errorf("%q: %v clusters %v %v, want [%d]", text, r.Glyphs, r.Clusters, err, want)
		}
	}
}

func TestNotoCBDTHasNoOutlines(t *testing.T) {
	f := loadColor(t, "NotoColorEmoji-CBDT-subset.ttf")
	if f.HasOutlines() || f.OutlineFormat() != OutlineNone {
		t.Fatal("the CBDT subset has no outline table")
	}
	if f.NumGlyphs() != 44 || f.UnitsPerEm() != 2048 || f.Colors() != nil {
		t.Errorf("glyphs %d, upem %d, colors %v", f.NumGlyphs(), f.UnitsPerEm(), f.Colors())
	}
	if m := f.Metrics(); m.Ascender == 0 || m.NumGlyphs != 44 {
		t.Errorf("metrics = %+v", m)
	}
	if a := f.Advance(13); a != 2550 {
		t.Errorf("advance = %d", a)
	}
	// Every glyph has an empty outline.
	for g := range GlyphID(f.NumGlyphs()) {
		var p Path
		if err := f.Outline(g, &p); err != nil || len(p.Segments) != 0 {
			t.Fatalf("Outline(%d) = %v, %d segments", g, err, len(p.Segments))
		}
	}
	if tight, control, err := f.GlyphBounds(13); err != nil || !tight.Empty() || !control.Empty() {
		t.Errorf("bounds = %v %v %v", tight, control, err)
	}
	if err := f.Outline(44, &Path{}); !errors.Is(err, ErrGlyphID) {
		t.Errorf("Outline(44) = %v, want ErrGlyphID", err)
	}
	// It shapes: sequences still make one glyph.
	for text, want := range map[string]GlyphID{smile: 13, flagUS: 22, keycap: 20, family: 31, thumb: 24, heart: 4, england: 23} {
		r, err := Shape(text, f)
		if err != nil || !reflect.DeepEqual(r.Glyphs, []GlyphID{want}) || !reflect.DeepEqual(r.Clusters, []int{0}) {
			t.Errorf("%q: %v clusters %v %v, want [%d]", text, r.Glyphs, r.Clusters, err, want)
		}
	}
	// The bitmaps.
	if s := f.BitmapStrikes(); len(s) != 1 || s[0].PpemX != 109 || s[0].PpemY != 109 || s[0].FromSbix {
		t.Fatalf("strikes = %+v", s)
	}
	b, ok := f.BestBitmap(13, 64)
	if !ok || b.Format != BitmapPNG || len(b.Data) != 3305 || !bytes.HasPrefix(b.Data, []byte("\x89PNG\r\n\x1a\n")) ||
		b.X != 0 || b.Y != 101-128 || b.Width != 136 || b.Height != 128 || b.Advance != 136 {
		t.Errorf("bitmap = %+v %v", b, ok)
	}
	if f.ColorFormats(13) != ColorBitmap {
		t.Errorf("formats = %v", f.ColorFormats(13))
	}
}

// An outline-less face made of an SVG table or an sbix table alone.
func TestOutlineLessFonts(t *testing.T) {
	base := fonttest.With(fonttest.TrueType(), fonttest.Table{Tag: "glyf"}, fonttest.Table{Tag: "loca"})
	svg := fonttest.With(base, fonttest.Table{Tag: "SVG ", Data: fonttest.SVG(fonttest.SVGDoc{First: 1, Last: 6, Data: []byte("<svg/>")})})
	sbix := fonttest.With(base, fonttest.Table{Tag: "sbix", Data: fonttest.Sbix(7, fonttest.SbixStrike{Ppem: 16, PPI: 72, Glyphs: map[int]fonttest.SbixGlyph{1: {Type: "png ", Data: pngStub(4, 4, 0)}}})})
	for name, data := range map[string][]byte{"svg": svg, "sbix": sbix, "plain": base} {
		f := mustParse(t, data)
		if f.HasOutlines() {
			t.Errorf("%s: HasOutlines", name)
		}
		if f.NumGlyphs() != 7 || f.Advance(1) != 600 || f.GlyphIndex('A') != 1 {
			t.Errorf("%s: glyphs %d advance %d", name, f.NumGlyphs(), f.Advance(1))
		}
		if err := f.Outline(1, &Path{}); err != nil {
			t.Errorf("%s: Outline: %v", name, err)
		}
		r, err := Shape("ABA", f)
		if err != nil || !reflect.DeepEqual(r.Glyphs, []GlyphID{1, 2, 1}) {
			t.Errorf("%s: Shape = %v %v", name, r, err)
		}
	}
	if mustParse(t, svg).ColorFormats(1) != ColorSVG || mustParse(t, sbix).ColorFormats(1) != ColorBitmap {
		t.Error("colour formats of the outline-less fonts")
	}
}

func TestParseSizeLimit(t *testing.T) {
	data := fonttest.TrueType()
	if _, err := Parse(data, WithMaxFileSize(len(data)-1)); !errors.Is(err, ErrLimit) {
		t.Errorf("limit below the size: %v", err)
	}
	if _, err := Parse(data, WithMaxFileSize(len(data))); err != nil {
		t.Errorf("limit at the size: %v", err)
	}
	if _, err := Parse(data, WithMaxFileSize(-1)); err != nil {
		t.Errorf("limit -1 means the default: %v", err)
	}
	if testing.Short() {
		return
	}
	// Installed fonts run to hundreds of megabytes, well past the web font
	// limit: padding after the last table makes a font of that size.
	big := append(append([]byte(nil), data...), make([]byte, 100<<20)...)
	if f, err := Parse(big); err != nil || f.NumGlyphs() != 7 {
		t.Errorf("100 MiB font: %v", err)
	}
	if _, err := Parse(big, WithMaxFileSize(64<<20)); !errors.Is(err, ErrLimit) {
		t.Errorf("64 MiB limit: %v", err)
	}
}

// Faces of a collection are chosen by index, and each keeps its own colour tables.
func TestColorCollection(t *testing.T) {
	plain := fonttest.TrueType()
	colored := fonttest.With(plain, fonttest.Table{Tag: "COLR", Data: fonttest.COLR(fonttest.COLRSpec{V0: []fonttest.V0Base{{Glyph: 1, Layers: [][2]int{{2, 0}}}}})},
		fonttest.Table{Tag: "CPAL", Data: fonttest.CPAL([][][4]byte{{{9, 8, 7, 255}}}, nil)})
	ttc := fonttest.Collection(plain, colored)
	if n, err := NumFaces(ttc); err != nil || n != 2 {
		t.Fatalf("NumFaces = %d %v", n, err)
	}
	f0, err := Parse(ttc)
	if err != nil || f0.HasColorGlyphs() {
		t.Errorf("face 0: colour glyphs %v %v", f0.HasColorGlyphs(), err)
	}
	f1, err := Parse(ttc, WithFace(1))
	if err != nil || !f1.HasColorGlyphs() || f1.ColorFormats(1) != ColorLayers {
		t.Fatalf("face 1: %v", err)
	}
	if c, ok := f1.PaletteColor(0, 0); !ok || c != (Color{9, 8, 7, 255}) {
		t.Errorf("palette = %v", c)
	}
	if _, err := Parse(ttc, WithFace(2)); !errors.Is(err, ErrFaceIndex) {
		t.Errorf("face 2: %v", err)
	}
}

// Some emoji fonts form family sequences with ligatures that start with the
// zero width joiner. Such a ligature is kept, while a joiner that stays a
// glyph of its own takes no advance and draws nothing.
func TestJoinerLigatures(t *testing.T) {
	// A=1 B=2 C=3 ... ZWJ is mapped to glyph 7, the space glyph is U+0020 -> 8.
	base := fonttest.Custom([][]byte{nil, square(),
		nil, nil, nil, nil, nil, nil, nil, nil},
		fonttest.CmapSub{Plat: 3, Enc: 10, Data: fonttest.Raw.Cmap12(map[int]int{'A': 1, 'B': 2, 'C': 3, 0x200D: 7, ' ': 8, 0x1F466: 4, 0x1F467: 5})})
	with := func(ligs ...fonttest.Ligature) *Face {
		return mustParse(t, fonttest.With(base, fonttest.Table{Tag: "GSUB", Data: fonttest.GSUBLigatures(ligs...)}))
	}
	// ZWJ + glyph 5 becomes glyph 9.
	f := with(fonttest.Ligature{Components: []int{7, 5}, To: 9})
	r, err := Shape("A\u200d\U0001F467", f)
	if err != nil || !reflect.DeepEqual(r.Glyphs, []GlyphID{1, 9}) {
		t.Errorf("ligature starting with ZWJ: %v %v", r.Glyphs, err)
	}
	// A joiner no ligature uses keeps no advance and is drawn as the space glyph.
	r, _ = Shape("A\u200dB", f)
	if len(r.Glyphs) != 3 || r.AdvanceX[1] != 0 || r.Glyphs[1] != 8 {
		t.Errorf("plain joiner: glyphs %v advances %v", r.Glyphs, r.AdvanceX)
	}
	// Without a space glyph the joiner leaves no glyph at all.
	noSpace := mustParse(t, fonttest.With(fonttest.Custom([][]byte{nil, square(), nil, nil, nil, nil, nil, nil},
		fonttest.CmapSub{Plat: 3, Enc: 10, Data: fonttest.Raw.Cmap12(map[int]int{'A': 1, 'B': 2, 0x200D: 7})})))
	r, _ = Shape("A\u200dB", noSpace)
	if !reflect.DeepEqual(r.Glyphs, []GlyphID{1, 2}) {
		t.Errorf("no space glyph: %v", r.Glyphs)
	}
}
