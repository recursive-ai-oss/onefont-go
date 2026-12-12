package onefont

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func dataFace(b testing.TB, name string) *Face {
	b.Helper()
	dir := os.Getenv("ONEFONT_TEST_FONTS")
	if dir == "" {
		if root := os.Getenv("ONEFONT_TEST_DATA"); root != "" {
			dir = filepath.Join(root, "fonts")
		}
	}
	if dir == "" {
		b.Skip("ONEFONT_TEST_FONTS and ONEFONT_TEST_DATA not set")
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		b.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	return f
}

func benchShape(b *testing.B, f *Face, text string, opts ...ShapeOption) {
	s := NewShaper()
	var run, check Run
	if err := s.Shape(&run, text, f, opts...); err != nil {
		b.Fatal(err)
	}
	// The result of the timed call must be what a fresh shaper gives, and
	// must be about as long as the text.
	if err := NewShaper().Shape(&check, text, f, opts...); err != nil {
		b.Fatal(err)
	}
	if run.Len() == 0 || run.Len() != check.Len() || run.Width() != check.Width() {
		b.Fatalf("unexpected result: %d glyphs, %d wide", run.Len(), run.Width())
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		if err := s.Shape(&run, text, f, opts...); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(run.Len()), "glyphs/op")
}

// BenchmarkShapeLatin shapes a paragraph of English into a reused Shaper and
// Run; the warm path allocates nothing.
func BenchmarkShapeLatin(b *testing.B) {
	f := dataFace(b, "NotoSans-Shaping-Subset.ttf")
	para := strings.Repeat("Efficient office workflow: AV To Wa fi fl ffi, the quick brown fox jumps over the lazy dog. ", 8)
	benchShape(b, f, para, WithScript("Latn"))
}

// BenchmarkShapeCJK shapes a paragraph of Japanese with kana and ideographs.
func BenchmarkShapeCJK(b *testing.B) {
	f := dataFace(b, "NotoSansCJK-Subset.otf")
	para := strings.Repeat("\u3042\u3044\u3046\u3048\u304a\u6f22\u5b57\u4eee\u540d\u3001\u65e5\u672c\u8a9e\u306e\u6587\u7ae0\u3002", 20)
	benchShape(b, f, para, WithScript("Hani"), WithLanguage("ja"))
}

// BenchmarkShapeHebrew shapes pointed Hebrew right to left, which runs the
// normaliser and the mark reordering.
func BenchmarkShapeHebrew(b *testing.B) {
	f := dataFace(b, "NotoSansHebrew-Subset-Regular.ttf")
	para := strings.Repeat("\u05d1\u05b0\u05bc\u05e8\u05b5\u05d0\u05e9\u05c1\u05b4\u05d9\u05ea \u05d1\u05b8\u05bc\u05e8\u05b8\u05d0 ", 20)
	benchShape(b, f, para, WithScript("Hebr"), WithDirection(DirectionRTL))
}

// BenchmarkShapeArabic shapes a paragraph of Arabic with marks, which runs
// the joining analysis and the mark reordering.
func BenchmarkShapeArabic(b *testing.B) {
	f := dataFace(b, "NotoSansArabic-Subset-Regular.ttf")
	para := strings.Repeat("\u0628\u0650\u0633\u0652\u0645\u0650 \u0627\u0644\u0644\u0651\u064e\u0647\u0650 \u0627\u0644\u0631\u0651\u064e\u062d\u0652\u0645\u064e\u0646\u0650 ", 20)
	benchShape(b, f, para, WithScript("Arab"), WithDirection(DirectionRTL))
}
