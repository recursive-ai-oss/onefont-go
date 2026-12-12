package otlayout

import (
	"testing"
)

// benchShaper holds a font's plan for the benchmark so that the loop times
// only the engine and the glyph mapping around it.
type benchShaper struct {
	f    *testFont
	plan *Plan
	gdef *GDEF
}

func newBenchShaper(tb testing.TB, font, script string) *benchShaper {
	f := dataFont(tb, font, 0)
	gdef := ParseGDEF(f.tables["GDEF"])
	pb := NewPlanBuilder(f.layout("GSUB", false), f.layout("GPOS", true), gdef, ScriptTags(script), nil)
	pb.AddDefaultFeatures(LTR)
	return &benchShaper{f, pb.Build(nil), gdef}
}

func (s *benchShaper) shape(b *Buffer, text []rune) {
	b.Reset()
	for i, r := range text {
		b.Add(r, s.f.cmap(r), uint32(i))
	}
	b.InitGlyphProps(s.gdef)
	b.SetMask(s.plan.GlobalMask())
	s.plan.ApplyGSUB(b)
	b.PreparePositions()
	for i, g := range b.ID {
		b.Ax[i] = s.f.advance(g)
	}
	s.plan.ApplyGPOS(b)
}

// BenchmarkApplyLatin times the substitution and positioning passes for a
// line of Latin text, shaping into a reused buffer.
func BenchmarkApplyLatin(b *testing.B) {
	s := newBenchShaper(b, "NotoSans-Shaping-Subset.ttf", "Latn")
	text := []rune("Efficient office workflow: AV To Wa fi fl ffi 1,000.50 the quick brown fox jumps over the lazy dog. ")
	var buf, fresh Buffer
	s.shape(&buf, text)
	s.shape(&fresh, text)
	if buf.Len() == 0 || buf.Len() >= len(text) {
		b.Fatalf("unexpected glyph count %d for %d characters", buf.Len(), len(text))
	}
	// A reused buffer must give what a fresh one gives.
	s.shape(&buf, text)
	if !equalU32(buf.ID, fresh.ID) || !equalI32(buf.Ax, fresh.Ax) || !equalI32(buf.Dx, fresh.Dx) {
		b.Fatal("reused buffer differs from a fresh one")
	}
	b.ReportAllocs()
	for b.Loop() {
		s.shape(&buf, text)
	}
	b.ReportMetric(float64(len(text)), "chars/op")
}

func equalU32(a, b []uint32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalI32(a, b []int32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
