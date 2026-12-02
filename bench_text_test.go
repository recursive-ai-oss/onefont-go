package onefont

import (
	"strings"
	"testing"
)

var (
	benchEnglish = strings.Repeat("The quick brown fox jumps over the lazy dog. It's 3.5 times faster than (most) others! ", 12)
	benchMixed   = strings.Repeat("Hello \u05e9\u05dc\u05d5\u05dd world \u0645\u0631\u062d\u0628\u0627 123 (\u05d0\u05d1) end. ", 14)
	benchCJK     = strings.Repeat("\u65e5\u672c\u8a9e\u306e\u30c6\u30ad\u30b9\u30c8\u3001\u6587\u7ae0\u3067\u3059\u3002", 60)
)

func BenchmarkBidi(b *testing.B) {
	for _, c := range []struct{ name, text string }{{"english", benchEnglish}, {"mixed", benchMixed}} {
		b.Run(c.name, func(b *testing.B) {
			var bd Bidi
			var order []int
			b.SetBytes(int64(len(c.text)))
			b.ReportAllocs()
			for b.Loop() {
				bd.Resolve(c.text, DirectionAuto)
				order = bd.VisualOrder(order, 0, len(c.text))
			}
		})
	}
}

func BenchmarkSegment(b *testing.B) {
	for _, c := range []struct{ name, text string }{{"english", benchEnglish}, {"mixed", benchMixed}, {"cjk", benchCJK}} {
		b.Run("line/"+c.name, func(b *testing.B) {
			var s Segmenter
			var dst []LineBreak
			b.SetBytes(int64(len(c.text)))
			b.ReportAllocs()
			for b.Loop() {
				dst = s.AppendLineBreaks(dst[:0], c.text)
			}
		})
		b.Run("grapheme/"+c.name, func(b *testing.B) {
			var s Segmenter
			var dst []int
			b.SetBytes(int64(len(c.text)))
			b.ReportAllocs()
			for b.Loop() {
				dst = s.AppendGraphemeBreaks(dst[:0], c.text)
			}
		})
		b.Run("word/"+c.name, func(b *testing.B) {
			var s Segmenter
			var dst []int
			b.SetBytes(int64(len(c.text)))
			b.ReportAllocs()
			for b.Loop() {
				dst = s.AppendWordBreaks(dst[:0], c.text)
			}
		})
		b.Run("sentence/"+c.name, func(b *testing.B) {
			var s Segmenter
			var dst []int
			b.SetBytes(int64(len(c.text)))
			b.ReportAllocs()
			for b.Loop() {
				dst = s.AppendSentenceBreaks(dst[:0], c.text)
			}
		})
	}
}
