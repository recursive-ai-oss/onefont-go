package bench

import (
	"bytes"
	"testing"

	"github.com/go-text/typesetting/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"recursiveai.org/go/onefont"
)

var parseFonts = []struct {
	name, file, text string
}{
	{"TrueType", fontLatin, rep("Efficient office workflow: AV To Wa fi fl ffi, the quick brown fox jumps over the lazy dog. ", 8)},
	{"CFF", fontCJK, rep("\u3042\u3044\u3046\u3048\u304a\u304b\u304d\u304f\u3051\u3053\u65e5\u672c\u8a9e\u4e00\u4e8c\u4e09\u306e\u3067\u3059ABC ", 20)},
}

// BenchmarkParse loads a face from bytes. onefont reads the table directory
// and the small header tables and leaves the rest for later; go-text reads
// and sanitises every table it models, x/image reads the directory and a few
// tables. "ParseUse" adds the first use (a cmap lookup, an advance and one
// outline) so deferred work is counted.
func BenchmarkParse(b *testing.B) {
	for _, pf := range parseFonts {
		data := readFont(b, pf.file)
		b.Run(pf.name+"/onefont", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if _, err := onefont.Parse(data); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(pf.name+"/xsfnt", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if _, err := sfnt.Parse(data); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(pf.name+"/gotext", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				if _, err := font.ParseTTF(bytes.NewReader(data)); err != nil {
					b.Fatal(err)
				}
			}
		})
		r := []rune(pf.text)[0]
		b.Run(pf.name+"-ParseUse/onefont", func(b *testing.B) {
			b.ReportAllocs()
			var p onefont.Path
			for b.Loop() {
				f, err := onefont.Parse(data)
				if err != nil {
					b.Fatal(err)
				}
				g := f.GlyphIndex(r)
				_ = f.Advance(g)
				p.Reset()
				if err := f.Outline(g, &p); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(pf.name+"-ParseUse/xsfnt", func(b *testing.B) {
			b.ReportAllocs()
			var buf sfnt.Buffer
			for b.Loop() {
				f, err := sfnt.Parse(data)
				if err != nil {
					b.Fatal(err)
				}
				g, _ := f.GlyphIndex(&buf, r)
				ppem := fixed.I(int(f.UnitsPerEm()))
				_, _ = f.GlyphAdvance(&buf, g, ppem, 0)
				if _, err := f.LoadGlyph(&buf, g, ppem, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(pf.name+"-ParseUse/gotext", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				f, err := font.ParseTTF(bytes.NewReader(data))
				if err != nil {
					b.Fatal(err)
				}
				g, _ := f.NominalGlyph(r)
				_ = f.HorizontalAdvance(g)
				_, _ = f.GlyphDataOutline(g)
			}
		})
	}
}

// BenchmarkCmap looks up every rune of a text on a warm face.
func BenchmarkCmap(b *testing.B) {
	for _, pf := range parseFonts {
		data := readFont(b, pf.file)
		runes := []rune(pf.text)
		of, gt := ofFace(b, data), gtFace(b, data)
		xf, err := sfnt.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(pf.name+"/onefont", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(runes)))
			for b.Loop() {
				for _, r := range runes {
					_ = of.GlyphIndex(r)
				}
			}
		})
		b.Run(pf.name+"/xsfnt", func(b *testing.B) {
			var buf sfnt.Buffer
			b.ReportAllocs()
			b.SetBytes(int64(len(runes)))
			for b.Loop() {
				for _, r := range runes {
					_, _ = xf.GlyphIndex(&buf, r)
				}
			}
		})
		b.Run(pf.name+"/gotext", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(runes)))
			for b.Loop() {
				for _, r := range runes {
					_, _ = gt.NominalGlyph(r)
				}
			}
		})
	}
}

func glyphsOf(of *onefont.Face, text string) []onefont.GlyphID {
	var g []onefont.GlyphID
	for _, r := range text {
		g = append(g, of.GlyphIndex(r))
	}
	return g
}

// BenchmarkAdvance reads the horizontal advance of every glyph of a text.
func BenchmarkAdvance(b *testing.B) {
	for _, pf := range parseFonts {
		data := readFont(b, pf.file)
		of, gt := ofFace(b, data), gtFace(b, data)
		xf, err := sfnt.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		gids := glyphsOf(of, pf.text)
		ppem := fixed.I(int(xf.UnitsPerEm()))
		b.Run(pf.name+"/onefont", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(gids)))
			for b.Loop() {
				for _, g := range gids {
					_ = of.Advance(g)
				}
			}
		})
		b.Run(pf.name+"/xsfnt", func(b *testing.B) {
			var buf sfnt.Buffer
			b.ReportAllocs()
			b.SetBytes(int64(len(gids)))
			for b.Loop() {
				for _, g := range gids {
					_, _ = xf.GlyphAdvance(&buf, sfnt.GlyphIndex(g), ppem, 0)
				}
			}
		})
		b.Run(pf.name+"/gotext", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(gids)))
			for b.Loop() {
				for _, g := range gids {
					_ = gt.HorizontalAdvance(font.GID(g))
				}
			}
		})
	}
}

// BenchmarkOutline loads the outline of every glyph of a text, at font units.
// onefont draws into a reused Path; the competitors return their own segment
// slices.
func BenchmarkOutline(b *testing.B) {
	for _, pf := range parseFonts {
		data := readFont(b, pf.file)
		of, gt := ofFace(b, data), gtFace(b, data)
		xf, err := sfnt.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		gids := glyphsOf(of, pf.text)
		ppem := fixed.I(int(xf.UnitsPerEm()))
		b.Run(pf.name+"/onefont", func(b *testing.B) {
			var p onefont.Path
			b.ReportAllocs()
			b.SetBytes(int64(len(gids)))
			for b.Loop() {
				for _, g := range gids {
					p.Reset()
					if err := of.Outline(g, &p); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
		b.Run(pf.name+"/xsfnt", func(b *testing.B) {
			var buf sfnt.Buffer
			b.ReportAllocs()
			b.SetBytes(int64(len(gids)))
			for b.Loop() {
				for _, g := range gids {
					if _, err := xf.LoadGlyph(&buf, sfnt.GlyphIndex(g), ppem, nil); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
		b.Run(pf.name+"/gotext", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(gids)))
			for b.Loop() {
				for _, g := range gids {
					_, _ = gt.GlyphDataOutline(font.GID(g))
				}
			}
		})
	}
}
