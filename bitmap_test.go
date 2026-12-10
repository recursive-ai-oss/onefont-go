package onefont

import (
	"bytes"
	"encoding/binary"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// pngStub is the start of a PNG file: enough for a reader of the header.
func pngStub(w, h int, tag byte) []byte {
	b := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0dIHDR")
	b = binary.BigEndian.AppendUint32(b, uint32(w))
	b = binary.BigEndian.AppendUint32(b, uint32(h))
	return append(b, tag)
}

func TestSbixBitmaps(t *testing.T) {
	p1, p2 := pngStub(20, 30, 1), pngStub(40, 60, 2)
	tbl := fonttest.Sbix(7,
		fonttest.SbixStrike{Ppem: 20, PPI: 72, Glyphs: map[int]fonttest.SbixGlyph{
			1: {X: 1, Y: -2, Type: "png ", Data: p1},
			2: {Type: "dupe", Data: []byte{0, 1}},
			3: {Type: "jpg ", Data: []byte("jpegdata")},
			4: {Type: "mask", Data: []byte("m")},
			5: {Type: "dupe", Data: []byte{0, 2}}, // dupe of a dupe: refused
		}},
		fonttest.SbixStrike{Ppem: 40, PPI: 72, Glyphs: map[int]fonttest.SbixGlyph{1: {X: 3, Y: -4, Type: "png ", Data: p2}}},
	)
	f := mustParse(t, fonttest.With(fonttest.TrueType(), fonttest.Table{Tag: "sbix", Data: tbl}))
	if got := f.BitmapStrikes(); len(got) != 2 || got[0].PpemY != 20 || got[1].PpemX != 40 || got[0].PPI != 72 || !got[0].FromSbix {
		t.Fatalf("strikes = %+v", got)
	}
	b, ok := f.BitmapAt(1, 0)
	if !ok || b.Format != BitmapPNG || !bytes.Equal(b.Data, p1) || b.X != 1 || b.Y != -2 || b.Width != 20 || b.Height != 30 || b.PpemY != 20 || b.Strike != 0 {
		t.Errorf("glyph 1 = %+v %v", b, ok)
	}
	if d, ok := f.BitmapAt(2, 0); !ok || !bytes.Equal(d.Data, p1) || d.X != 1 {
		t.Errorf("dupe = %+v %v", d, ok)
	}
	if j, ok := f.BitmapAt(3, 0); !ok || j.Format != BitmapJPEG || string(j.Data) != "jpegdata" || j.Width != 0 {
		t.Errorf("jpeg = %+v %v", j, ok)
	}
	for _, g := range []GlyphID{0, 4, 5, 6, 99} {
		if _, ok := f.BitmapAt(g, 0); ok {
			t.Errorf("glyph %d should have no bitmap", g)
		}
	}
	// Strike choice: the smallest at least as big, else the largest.
	for _, c := range []struct{ ppem, strike int }{{10, 0}, {20, 0}, {21, 1}, {40, 1}, {100, 1}} {
		if b, ok := f.BestBitmap(1, c.ppem); !ok || b.Strike != c.strike {
			t.Errorf("BestBitmap(ppem %d) = strike %d, want %d", c.ppem, b.Strike, c.strike)
		}
	}
	// Glyph 2 exists only in strike 0, so every size uses it.
	if b, ok := f.BestBitmap(2, 40); !ok || b.Strike != 0 {
		t.Errorf("BestBitmap(2, 40) = %+v %v", b, ok)
	}
	if f.ColorFormats(1) != ColorBitmap || f.ColorFormats(4) != 0 || !f.HasColorGlyphs() {
		t.Errorf("formats = %v %v", f.ColorFormats(1), f.ColorFormats(4))
	}
}

func TestCBDTBitmaps(t *testing.T) {
	a, b, c, d, e := pngStub(8, 8, 'a'), pngStub(9, 9, 'b'), pngStub(10, 10, 'c'), pngStub(11, 11, 'd'), pngStub(12, 12, 'e')
	cblc, cbdt := fonttest.CBLCCBDT(
		fonttest.CBStrike{PpemX: 16, PpemY: 16, Subs: []fonttest.CBSub{
			{IndexFormat: 1, ImageFormat: 17, First: 1, Glyphs: []fonttest.CBGlyph{
				{Width: 8, Height: 8, BearingX: 1, BearingY: 7, Advance: 9, PNG: a},
				{Width: 9, Height: 9, BearingX: -1, BearingY: 8, Advance: 10, PNG: b},
			}},
			{IndexFormat: 3, ImageFormat: 18, First: 3, Glyphs: []fonttest.CBGlyph{
				{Width: 10, Height: 10, BearingX: 0, BearingY: 10, Advance: 11, PNG: c},
			}},
			{IndexFormat: 4, ImageFormat: 17, Glyphs: []fonttest.CBGlyph{
				{ID: 5, Width: 11, Height: 11, BearingX: 2, BearingY: 9, Advance: 12, PNG: d},
				{ID: 6, Width: 12, Height: 12, BearingX: 2, BearingY: 9, Advance: 12, PNG: e},
			}},
		}},
		fonttest.CBStrike{PpemX: 32, PpemY: 32, Subs: []fonttest.CBSub{
			// Formats 2 and 5 share one size and metrics; the images are equal length.
			{IndexFormat: 2, ImageFormat: 19, First: 1, Glyphs: []fonttest.CBGlyph{
				{Width: 20, Height: 20, BearingX: 3, BearingY: 18, Advance: 22, PNG: pngStub(1, 1, 'x')},
				{Width: 20, Height: 20, BearingX: 3, BearingY: 18, Advance: 22, PNG: pngStub(1, 1, 'y')},
			}},
			{IndexFormat: 5, ImageFormat: 19, Glyphs: []fonttest.CBGlyph{
				{ID: 4, Width: 21, Height: 21, BearingX: 4, BearingY: 19, Advance: 23, PNG: pngStub(1, 1, 'z')},
				{ID: 6, Width: 21, Height: 21, BearingX: 4, BearingY: 19, Advance: 23, PNG: pngStub(1, 1, 'w')},
			}},
		}},
	)
	f := mustParse(t, fonttest.With(fonttest.TrueType(), fonttest.Table{Tag: "CBLC", Data: cblc}, fonttest.Table{Tag: "CBDT", Data: cbdt}))
	strikes := f.BitmapStrikes()
	if len(strikes) != 2 || strikes[0].PpemX != 16 || strikes[1].PpemY != 32 || strikes[0].FromSbix {
		t.Fatalf("strikes = %+v", strikes)
	}
	type want struct {
		g      GlyphID
		strike int
		data   []byte
		x, y   int
		w, h   int
		adv    int
	}
	for _, w := range []want{
		{1, 0, a, 1, -1, 8, 8, 9}, {2, 0, b, -1, -1, 9, 9, 10}, {3, 0, c, 0, 0, 10, 10, 11},
		{5, 0, d, 2, -2, 11, 11, 12}, {6, 0, e, 2, -3, 12, 12, 12},
		{1, 1, pngStub(1, 1, 'x'), 3, -2, 20, 20, 22}, {2, 1, pngStub(1, 1, 'y'), 3, -2, 20, 20, 22},
		{4, 1, pngStub(1, 1, 'z'), 4, -2, 21, 21, 23}, {6, 1, pngStub(1, 1, 'w'), 4, -2, 21, 21, 23},
	} {
		got, ok := f.BitmapAt(w.g, w.strike)
		if !ok || !bytes.Equal(got.Data, w.data) || got.X != w.x || got.Y != w.y || got.Width != w.w || got.Height != w.h || got.Advance != w.adv || got.Format != BitmapPNG {
			t.Errorf("glyph %d strike %d = %+v %v, want %+v", w.g, w.strike, got, ok, w)
		}
	}
	for _, c := range []struct {
		g      GlyphID
		strike int
	}{{4, 0}, {0, 0}, {3, 1}, {5, 1}, {7, 0}} {
		if _, ok := f.BitmapAt(c.g, c.strike); ok {
			t.Errorf("glyph %d strike %d should have no bitmap", c.g, c.strike)
		}
	}
	if b, ok := f.BestBitmap(6, 20); !ok || b.Strike != 1 {
		t.Errorf("BestBitmap(6, 20) = %+v %v", b, ok)
	}
	// A font with only CBDT and CBLC has no outlines but parses and has metrics.
	if f.ColorFormats(1) != ColorBitmap {
		t.Errorf("formats = %v", f.ColorFormats(1))
	}
}

func TestSVGDocuments(t *testing.T) {
	doc1, doc2 := []byte("<svg id=\"glyph1\"/>"), []byte{0x1f, 0x8b, 8, 0, 1}
	f := mustParse(t, fonttest.With(fonttest.TrueType(), fonttest.Table{Tag: "SVG ", Data: fonttest.SVG(
		fonttest.SVGDoc{First: 1, Last: 2, Data: doc1},
		fonttest.SVGDoc{First: 4, Last: 6, Data: doc2},
	)}))
	for _, c := range []struct {
		g           GlyphID
		data        []byte
		compressed  bool
		first, last GlyphID
	}{{1, doc1, false, 1, 2}, {2, doc1, false, 1, 2}, {5, doc2, true, 4, 6}} {
		d, ok := f.SVGDocument(c.g)
		if !ok || !bytes.Equal(d.Data, c.data) || d.Compressed != c.compressed || d.First != c.first || d.Last != c.last {
			t.Errorf("glyph %d = %+v %v", c.g, d, ok)
		}
	}
	if _, ok := f.SVGDocument(3); ok {
		t.Error("glyph 3 has no document")
	}
	if f.ColorFormats(5) != ColorSVG || f.ColorFormats(3) != 0 {
		t.Errorf("formats = %v %v", f.ColorFormats(5), f.ColorFormats(3))
	}
}

func TestBitmapTablesHostile(t *testing.T) {
	p := pngStub(2, 2, 0)
	cblc, cbdt := fonttest.CBLCCBDT(fonttest.CBStrike{PpemX: 16, PpemY: 16, Subs: []fonttest.CBSub{
		{IndexFormat: 1, ImageFormat: 18, First: 1, Glyphs: []fonttest.CBGlyph{{Width: 2, Height: 2, PNG: p}, {Width: 2, Height: 2, PNG: p}}},
		{IndexFormat: 4, ImageFormat: 17, Glyphs: []fonttest.CBGlyph{{ID: 5, Width: 2, Height: 2, PNG: p}}},
	}})
	sbix := fonttest.Sbix(7, fonttest.SbixStrike{Ppem: 8, PPI: 72, Glyphs: map[int]fonttest.SbixGlyph{1: {Type: "png ", Data: p}, 2: {Type: "dupe", Data: []byte{0, 2}}}})
	svg := fonttest.SVG(fonttest.SVGDoc{First: 1, Last: 3, Data: []byte("<svg/>")})
	for name, tbl := range map[string][]byte{"CBLC": cblc, "CBDT": cbdt, "sbix": sbix, "SVG ": svg} {
		for n := 0; n <= len(tbl); n++ {
			for _, flip := range []bool{false, true} {
				data := append([]byte(nil), tbl...)
				if flip && n < len(data) {
					data[n] ^= 0xFF
				} else if flip {
					continue
				} else {
					data = data[:n]
				}
				tables := []fonttest.Table{{Tag: name, Data: data}}
				if name == "CBLC" {
					tables = append(tables, fonttest.Table{Tag: "CBDT", Data: cbdt})
				}
				if name == "CBDT" {
					tables = append(tables, fonttest.Table{Tag: "CBLC", Data: cblc})
				}
				f, err := Parse(fonttest.With(fonttest.TrueType(), tables...))
				if err != nil {
					t.Fatal(err)
				}
				for g := GlyphID(0); g < 9; g++ {
					f.ColorFormats(g)
					f.BestBitmap(g, 12)
					f.SVGDocument(g)
				}
			}
		}
	}
}

func FuzzBitmapTables(f *testing.F) {
	p := pngStub(2, 2, 0)
	cblc, cbdt := fonttest.CBLCCBDT(fonttest.CBStrike{PpemX: 16, PpemY: 16, Subs: []fonttest.CBSub{
		{IndexFormat: 1, ImageFormat: 18, First: 1, Glyphs: []fonttest.CBGlyph{{Width: 2, Height: 2, PNG: p}}},
		{IndexFormat: 5, ImageFormat: 19, Glyphs: []fonttest.CBGlyph{{ID: 4, Width: 2, Height: 2, PNG: p}}},
	}})
	f.Add(cblc, cbdt, fonttest.Sbix(7, fonttest.SbixStrike{Ppem: 8, Glyphs: map[int]fonttest.SbixGlyph{1: {Type: "png ", Data: p}}}), fonttest.SVG(fonttest.SVGDoc{First: 1, Last: 3, Data: []byte("<svg/>")}))
	f.Fuzz(func(t *testing.T, cblc, cbdt, sbix, svg []byte) {
		face, err := Parse(fonttest.With(fonttest.TrueType(),
			fonttest.Table{Tag: "CBLC", Data: cblc}, fonttest.Table{Tag: "CBDT", Data: cbdt},
			fonttest.Table{Tag: "sbix", Data: sbix}, fonttest.Table{Tag: "SVG ", Data: svg}))
		if err != nil {
			return
		}
		for g := GlyphID(0); g < 9; g++ {
			face.ColorFormats(g)
			face.BestBitmap(g, 12)
		}
	})
}
