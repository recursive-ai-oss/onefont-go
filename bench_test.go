package onefont

import (
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

type discard struct{}

func (discard) MoveTo(x, y float32)              {}
func (discard) LineTo(x, y float32)              {}
func (discard) QuadTo(cx, cy, x, y float32)      {}
func (discard) CubicTo(a, b, c, d, x, y float32) {}
func (discard) Close()                           {}

func benchFonts(b *testing.B) map[string][]byte {
	fonts := map[string][]byte{"synthetic-ttf": fonttest.TrueType(), "synthetic-cff": fonttest.CFF()}
	if dir := os.Getenv("ONEFONT_KIT_DIR"); dir != "" {
		for name, file := range map[string]string{"noto-ttf": "NotoSans-Subset-Regular.ttf", "noto-cjk-cff": "NotoSansCJK-Subset.otf"} {
			if data, err := os.ReadFile(filepath.Join(dir, "fonts", file)); err == nil {
				fonts[name] = data
			}
		}
	}
	return fonts
}

func BenchmarkParse(b *testing.B) {
	for name, data := range benchFonts(b) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Parse(data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkGlyphIndex(b *testing.B) {
	for name, data := range benchFonts(b) {
		f := mustParse(b, data)
		if f.GlyphIndex('A') == 0 {
			b.Fatalf("%s maps no 'A'", name)
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			r := rune('A')
			for b.Loop() {
				f.GlyphIndex(r)
				r++
				if r > 'Z' {
					r = 'A'
				}
			}
		})
	}
}

func BenchmarkOutline(b *testing.B) {
	for name, data := range benchFonts(b) {
		f := mustParse(b, data)
		g := f.GlyphIndex('A')
		var p Path
		if err := f.Outline(g, &p); err != nil || len(p.Segments) == 0 {
			b.Fatalf("%s: glyph %d: %v, %d segments", name, g, err, len(p.Segments))
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := f.Outline(g, discard{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
