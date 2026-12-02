package bench

import (
	"bytes"
	"math"
	"testing"
	"unicode/utf8"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"recursiveai.org/go/onefont"
)

// gtFace loads a go-text face.
func gtFace(tb testing.TB, data []byte) *font.Face {
	tb.Helper()
	f, err := font.ParseTTF(bytes.NewReader(data))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

func ofFace(tb testing.TB, data []byte) *onefont.Face {
	tb.Helper()
	f, err := onefont.Parse(data)
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// gtInput builds the competitor's input for one segment at one font unit per
// pixel, so advances come back as font units times 64.
func gtInput(face *font.Face, s seg, runes []rune) shaping.Input {
	sc, err := language.ParseScript(s.script)
	if err != nil {
		panic(err)
	}
	dir := di.DirectionLTR
	if s.rtl {
		dir = di.DirectionRTL
	}
	return shaping.Input{
		Text: runes, RunStart: 0, RunEnd: len(runes),
		Direction: dir, Face: face,
		Size:   fixed.I(int(face.Upem())),
		Script: sc, Language: language.NewLanguage(s.lang),
	}
}

func ofOpts(s seg) []onefont.ShapeOption {
	o := []onefont.ShapeOption{onefont.WithDefaultScript(s.script), onefont.WithDirection(dirOf(s.rtl))}
	if s.lang != "" {
		o = append(o, onefont.WithLanguage(s.lang))
	}
	return o
}

// TestShapeAgrees compares both libraries glyph by glyph on every shape row:
// glyph IDs, clusters (as rune indices), advances and offsets, in font units.
// The benchmarks run only on rows where this holds; Benchmark names of rows
// that differ are listed in knownDiffs with the reason.
func TestShapeAgrees(t *testing.T) {
	for _, row := range shapeRows {
		t.Run(row.name, func(t *testing.T) {
			data := readFont(t, row.font)
			of, gt := ofFace(t, data), gtFace(t, data)
			sh := onefont.NewShaper()
			var hb shaping.HarfbuzzShaper
			var run onefont.Run
			var total, bad, advOff int
			for _, s := range row.segs {
				runes := []rune(s.text)
				if err := sh.Shape(&run, s.text, of, ofOpts(s)...); err != nil {
					t.Fatal(err)
				}
				out := hb.Shape(gtInput(gt, s, runes))
				if len(out.Glyphs) != run.Len() {
					t.Fatalf("%q: %d glyphs vs %d", s.text, run.Len(), len(out.Glyphs))
				}
				for i, g := range out.Glyphs {
					total++
					if g.GlyphID == 0 {
						t.Fatalf("%q: the font has no glyph for part of the text (.notdef at glyph %d)", s.text, i)
					}
					// Cluster: byte offset to rune index.
					rc := utf8.RuneCountInString(s.text[:run.Clusters[i]])
					adv := int32(math.Round(float64(g.Advance) / 64))
					ox, oy := int32(math.Round(float64(g.XOffset)/64)), int32(math.Round(float64(g.YOffset)/64))
					if onefont.GlyphID(g.GlyphID) != run.Glyphs[i] || g.TextIndex() != rc ||
						adv != run.AdvanceX[i] || ox != run.OffsetX[i] || oy != run.OffsetY[i] {
						bad++
						if bad <= 5 {
							t.Errorf("glyph %d of %q: onefont gid=%d cl=%d adv=%d off=%d,%d; go-text gid=%d cl=%d adv=%d off=%d,%d",
								i, s.text, run.Glyphs[i], rc, run.AdvanceX[i], run.OffsetX[i], run.OffsetY[i],
								g.GlyphID, g.TextIndex(), adv, ox, oy)
						}
					}
					if g.Advance%64 != 0 {
						advOff++
					}
				}
			}
			t.Logf("%s: %d glyphs compared, %d differ", row.name, total, bad)
		})
	}
}

// TestParseAgrees checks that the three parsers agree on advances and on the
// outline geometry of the glyphs of a text.
func TestParseAgrees(t *testing.T) {
	for _, tc := range []struct{ font, text string }{
		{fontLatin, rep("Efficient office workflow: AV To Wa fi fl ffi, the quick brown fox jumps over the lazy dog. ", 1)},
		{fontCJK, "\u3042\u3044\u3046\u3048\u304a\u304b\u304d\u304f\u3051\u3053\u65e5\u672c\u8a9e\u4e00\u4e8c\u4e09\u306e\u3067\u3059 ABC"},
	} {
		t.Run(tc.font, func(t *testing.T) {
			data := readFont(t, tc.font)
			of, gt := ofFace(t, data), gtFace(t, data)
			xf, err := sfnt.Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			upem := fixed.I(int(xf.UnitsPerEm()))
			var buf sfnt.Buffer
			n, nseg := 0, 0
			for _, r := range tc.text {
				g := of.GlyphIndex(r)
				gg, ok := gt.NominalGlyph(r)
				xg, err := xf.GlyphIndex(&buf, r)
				if err != nil || !ok || uint32(g) != uint32(gg) || uint16(g) != uint16(xg) {
					t.Fatalf("cmap %U: onefont %d, go-text %d/%v, sfnt %d/%v", r, g, gg, ok, xg, err)
				}
				xa, err := xf.GlyphAdvance(&buf, xg, upem, 0)
				if err != nil {
					t.Fatal(err)
				}
				if int32(gt.HorizontalAdvance(gg)) != of.Advance(g) || int32(xa>>6) != of.Advance(g) {
					t.Fatalf("advance %U: onefont %d, go-text %v, sfnt %v", r, of.Advance(g), gt.HorizontalAdvance(gg), xa>>6)
				}
				var p onefont.Path
				if err := of.Outline(g, &p); err != nil {
					t.Fatal(err)
				}
				want := ofPoints(&p)
				if got := gtPoints(t, gt, gg); !samePoints(want, got, 0.02) {
					t.Fatalf("go-text outline of %U differs: onefont %d points, go-text %d", r, len(want), len(got))
				}
				xs, err := xf.LoadGlyph(&buf, xg, upem, nil)
				if err != nil {
					t.Fatal(err)
				}
				if got := sfntPoints(xs); !samePoints(want, got, 0.51) { // sfnt rounds implied TrueType points to whole units
					t.Fatalf("sfnt outline of %U differs: onefont %d points, sfnt %d", r, len(want), len(got))
				}
				n++
				nseg += len(p.Segments)
			}
			t.Logf("%d glyphs, %d onefont segments, all equal", n, nseg)
		})
	}
}

type pt struct {
	kind byte
	x, y float32
}

// ofPoints lists every drawing point with its command kind; closes are
// dropped because the competitors do not report them.
func ofPoints(p *onefont.Path) []pt {
	var o []pt
	for _, s := range p.Segments {
		n := 0
		var k byte
		switch s.Kind {
		case onefont.PathMove:
			n, k = 1, 'm'
		case onefont.PathLine:
			n, k = 1, 'l'
		case onefont.PathQuad:
			n, k = 2, 'q'
		case onefont.PathCubic:
			n, k = 3, 'c'
		}
		for i := range n {
			o = append(o, pt{k, s.Pts[i].X, s.Pts[i].Y})
		}
	}
	return o
}

func gtPoints(t testing.TB, f *font.Face, g font.GID) []pt {
	d, ok := f.GlyphData(g).(font.GlyphOutline)
	if !ok {
		return nil
	}
	var o []pt
	for _, s := range d.Segments {
		k := "mlqc"[s.Op]
		for _, a := range s.ArgsSlice() {
			o = append(o, pt{k, a.X, a.Y})
		}
	}
	return o
}

// sfnt's y axis points down; flip it to y up.
func sfntPoints(segs sfnt.Segments) []pt {
	var o []pt
	for _, s := range segs {
		k := "mlqc"[s.Op]
		n := map[byte]int{'m': 1, 'l': 1, 'q': 2, 'c': 3}[k]
		for i := range n {
			o = append(o, pt{k, float32(s.Args[i].X) / 64, -float32(s.Args[i].Y) / 64})
		}
	}
	return o
}

// trim removes, from every contour, a final line back to the contour's start:
// the libraries differ in whether they draw the closing edge explicitly.
func trim(a []pt) []pt {
	var o []pt
	for i, p := range a {
		last := i+1 == len(a) || a[i+1].kind == 'm'
		if last && p.kind == 'l' {
			start := len(o) - 1
			for start >= 0 && o[start].kind != 'm' {
				start--
			}
			if start >= 0 && o[start].x == p.x && o[start].y == p.y {
				continue
			}
		}
		o = append(o, p)
	}
	return o
}

func samePoints(a, b []pt, tol float64) bool {
	a, b = trim(a), trim(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].kind != b[i].kind || math.Abs(float64(a[i].x-b[i].x)) > tol || math.Abs(float64(a[i].y-b[i].y)) > tol {
			return false
		}
	}
	return true
}
