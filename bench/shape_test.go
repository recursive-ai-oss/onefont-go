package bench

import (
	"testing"

	"github.com/go-text/typesetting/shaping"
	"recursiveai.org/go/onefont"
)

// BenchmarkShape shapes each row's text with a reused shaper, warm: onefont
// into a reused Run, go-text through one HarfbuzzShaper (its API returns a
// fresh Output per call, so its allocations are part of its cost). The
// "gotext" rows skip glyph extents, as onefont computes none; "gotext-ext" is
// its default Shape, which does. Runs are pre-split by script and direction,
// so both shape identical pieces. SetBytes counts UTF-8 text bytes.
func BenchmarkShape(b *testing.B) {
	for _, row := range shapeRows {
		data := readFont(b, row.font)
		of, gt := ofFace(b, data), gtFace(b, data)
		inputs := make([]shaping.Input, len(row.segs))
		for i, s := range row.segs {
			inputs[i] = gtInput(gt, s, []rune(s.text))
		}
		b.Run(row.name+"/onefont", func(b *testing.B) {
			sh := onefont.NewShaper()
			var run onefont.Run
			optsOf := make([][]onefont.ShapeOption, len(row.segs))
			for i, s := range row.segs {
				optsOf[i] = ofOpts(s)
			}
			glyphs := 0
			for i, s := range row.segs { // warm up and check
				if err := sh.Shape(&run, s.text, of, optsOf[i]...); err != nil {
					b.Fatal(err)
				}
				glyphs += run.Len()
			}
			b.ReportAllocs()
			b.SetBytes(int64(row.bytes()))
			for b.Loop() {
				for i, s := range row.segs {
					if err := sh.Shape(&run, s.text, of, optsOf[i]...); err != nil {
						b.Fatal(err)
					}
				}
			}
			b.ReportMetric(float64(glyphs), "glyphs/op")
		})
		for _, ext := range []bool{false, true} {
			name := "/gotext"
			if ext {
				name = "/gotext-ext"
			}
			b.Run(row.name+name, func(b *testing.B) {
				var hb shaping.HarfbuzzShaper
				glyphs := 0
				for _, in := range inputs {
					glyphs += len(hb.Shape(in).Glyphs)
				}
				b.ReportAllocs()
				b.SetBytes(int64(row.bytes()))
				for b.Loop() {
					for _, in := range inputs {
						if ext {
							_ = hb.Shape(in)
						} else {
							_ = hb.ShapeNoExtents(in)
						}
					}
				}
				b.ReportMetric(float64(glyphs), "glyphs/op")
			})
		}
	}
}
