package onefont

import (
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// A walk of a real COLR version 1 graph allocates nothing.
func BenchmarkColorsWalk(b *testing.B) {
	f := loadColor(b, "NotoColorEmoji-COLRv1-subset.ttf")
	c := f.Colors()
	root, _ := c.Root(42) // the flag of the United States: 297 nodes
	count := func() int {
		n := 0
		if err := c.Walk(root, func(int, Paint) bool { n++; return true }); err != nil {
			b.Fatal(err)
		}
		return n
	}
	if n := count(); n != 297 {
		b.Fatalf("walk visited %d nodes, want 297", n)
	}
	b.ReportAllocs()
	var n int
	for b.Loop() {
		n += count()
	}
	_ = n
}

// Decoding one gradient paint and its colour stops.
func BenchmarkColorsPaint(b *testing.B) {
	f := loadColor(b, "NotoColorEmoji-COLRv1-subset.ttf")
	c := f.Colors()
	var grad PaintRef
	c.Walk(mustRoot(c, 37), func(_ int, p Paint) bool {
		if p.Kind == PaintGlyph && grad.IsZero() {
			if q, err := c.Paint(p.Child); err == nil && q.Kind == PaintRadialGradient {
				grad = p.Child
			}
		}
		return true
	})
	if grad.IsZero() {
		b.Fatal("no gradient found")
	}
	stops := make([]ColorStop, 0, 16)
	b.ReportAllocs()
	for b.Loop() {
		p, err := c.Paint(grad)
		if err != nil {
			b.Fatal(err)
		}
		stops = c.AppendStops(stops[:0], &p)
	}
	if len(stops) == 0 {
		b.Fatal("no stops")
	}
}

func mustRoot(c *Colors, g GlyphID) PaintRef {
	r, ok := c.Root(g)
	if !ok {
		panic("no paint")
	}
	return r
}

func BenchmarkBestBitmap(b *testing.B) {
	f := loadColor(b, "NotoColorEmoji-CBDT-subset.ttf")
	if bm, ok := f.BestBitmap(22, 32); !ok || len(bm.Data) != 5618 {
		b.Fatalf("bitmap = %v %v", len(bm.Data), ok)
	}
	b.ReportAllocs()
	for b.Loop() {
		f.BestBitmap(22, 32)
	}
}

// Shaping through the AAT state machine, with a ligature subtable that
// joins every A B pair.
func BenchmarkShapeMorx(b *testing.B) {
	comps := make([]int, 12)
	comps[1] = 1
	body := fonttest.MorxLigature(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1, 0}, {0, 0, 0, 0, 0, 2}}, [][]int{{0, 0, 0}, {1, 0x8000, 0}, {0, 0xA000, 0}},
		[]uint32{0, 0xC0000000}, comps, []int{0, 9})
	f := morxFont(b, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 2, Body: body}))
	text := strings.Repeat("ABCABAB", 40)
	var s Shaper
	var run Run
	if err := s.Shape(&run, text, f); err != nil || run.Len() != 160 {
		b.Fatalf("shape: %v %d", err, run.Len())
	}
	b.ReportAllocs()
	for b.Loop() {
		s.Shape(&run, text, f)
	}
}
