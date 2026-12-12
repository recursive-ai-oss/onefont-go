package onefont

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Benchmarks of many different short labels, the work of a layout that shapes
// a table or a UI: nothing repeats, so no per-text result can be reused.

func labelFace(b *testing.B, name string) *Face {
	b.Helper()
	path := name
	if name == "Liberation" {
		path = "testdata/fonts/LiberationSans-Regular.ttf"
	} else {
		path = filepath.Join(os.Getenv("ONEFONT_TEST_FONTS"), name)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		b.Skip(err)
	}
	f, err := Parse(data)
	if err != nil {
		b.Fatal(err)
	}
	return f
}

func benchLabels(b *testing.B, f *Face, mk func(i int) string, opts ...ShapeOption) {
	const n = 20000
	labels := make([]string, n)
	for i := range labels {
		labels[i] = mk(i)
	}
	s := NewShaper()
	var run Run
	for _, l := range labels[:200] {
		if err := s.Shape(&run, l, f, opts...); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		s.Shape(&run, labels[i], f, opts...)
		i++
		if i == n {
			i = 0
		}
	}
}

func BenchmarkShapeLabels(b *testing.B) {
	b.Run("latin", func(b *testing.B) {
		benchLabels(b, labelFace(b, "Liberation"), func(i int) string { return fmt.Sprintf("Item number %d", i) })
	})
	b.Run("latin-noto", func(b *testing.B) {
		benchLabels(b, labelFace(b, "NotoSans-Shaping-Subset.ttf"), func(i int) string { return fmt.Sprintf("Item number %d", i) })
	})
	b.Run("arabic", func(b *testing.B) {
		benchLabels(b, labelFace(b, "NotoSansArabic-Subset-Regular.ttf"), func(i int) string {
			return "\u0628\u0650\u0633\u0652\u0645\u0650 \u0627\u0644\u0644\u0651\u064e\u0647\u0650 " + fmt.Sprint(i)
		}, WithDirection(DirectionRTL))
	})
	b.Run("devanagari", func(b *testing.B) {
		benchLabels(b, labelFace(b, "NotoSansDevanagari-Subset-Regular.ttf"), func(i int) string {
			return "\u0938\u094d\u0924\u0947 \u0915\u094d\u0937\u093f \u0928\u092e\u0938\u094d\u0924\u0947 " + fmt.Sprint(i)
		})
	})
}
