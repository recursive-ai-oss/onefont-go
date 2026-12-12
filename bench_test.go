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
	if dir := os.Getenv("ONEFONT_TEST_DATA"); dir != "" {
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

func varFonts() map[string][]byte {
	fonts := map[string][]byte{"synthetic-gvar": fonttest.VariableTrueType(true), "synthetic-cff2": fonttest.CFF2()}
	if dir := os.Getenv("ONEFONT_TEST_DATA"); dir != "" {
		for name, file := range map[string]string{"noto-gvar": "NotoSans-Variable-Subset.ttf", "noto-cjk-cff2": "NotoSansCJK-Variable-Subset.otf"} {
			if data, err := os.ReadFile(filepath.Join(dir, "fonts", file)); err == nil {
				fonts[name] = data
			}
		}
	}
	return fonts
}

// BenchmarkInstance measures creating an instance of an already loaded face.
func BenchmarkInstance(b *testing.B) {
	for name, data := range varFonts() {
		f := mustParse(b, data)
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := f.Instance(Variation{MakeTag("wght"), 650}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkInstanceOutline draws one glyph at a non-default instance.
func BenchmarkInstanceOutline(b *testing.B) {
	for name, data := range varFonts() {
		f := mustParse(b, data)
		in := mustInstance(b, f, Variation{MakeTag("wght"), 700})
		g := f.GlyphIndex('A')
		defPath, _ := f.GlyphPath(g)
		varPath, err := in.GlyphPath(g)
		if err != nil || len(varPath.Segments) == 0 || len(varPath.Segments) != len(defPath.Segments) {
			b.Fatalf("%s: %v, %d vs %d segments", name, err, len(varPath.Segments), len(defPath.Segments))
		}
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := in.Outline(g, discard{}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
