package bench

import (
	"testing"

	"github.com/rivo/uniseg"
	"golang.org/x/text/unicode/bidi"
	"recursiveai.org/go/onefont"
)

var textRows = []struct{ name, text string }{
	{"English", textEnglish}, {"Mixed", textMixed}, {"CJK", textCJK}, {"Emoji", textEmoji},
}

// BenchmarkBidi resolves the paragraph and lists its runs in visual order:
// onefont Bidi.Resolve (reused) with Runs; x/text bidi Paragraph.SetString
// and Order (a new Paragraph per call: its API has no reset).
func BenchmarkBidi(b *testing.B) {
	for _, row := range textRows[:3] {
		b.Run(row.name+"/onefont", func(b *testing.B) {
			var bd onefont.Bidi
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				bd.Resolve(row.text, onefont.DirectionAuto)
				n := 0
				for _, p := range bd.Paragraphs() {
					for range bd.Runs(p.Start, p.End) {
						n++
					}
				}
				_ = n
			}
		})
		b.Run(row.name+"/xtext", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				var p bidi.Paragraph
				if _, err := p.SetString(row.text); err != nil {
					b.Fatal(err)
				}
				o, err := p.Order()
				if err != nil {
					b.Fatal(err)
				}
				_ = o.NumRuns()
			}
		})
	}
}

// BenchmarkSegment cuts a text into graphemes, line break opportunities,
// words and sentences. onefont appends into a reused slice; uniseg's
// First*InString functions are called in a loop (they allocate nothing).
func BenchmarkSegment(b *testing.B) {
	for _, row := range textRows {
		b.Run("Grapheme/"+row.name+"/onefont", func(b *testing.B) {
			var s onefont.Segmenter
			var dst []int
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				dst = s.AppendGraphemeBreaks(dst[:0], row.text)
			}
		})
		b.Run("Grapheme/"+row.name+"/uniseg", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				t, state := row.text, -1
				for len(t) > 0 {
					_, t, _, state = uniseg.FirstGraphemeClusterInString(t, state)
				}
			}
		})
		b.Run("Line/"+row.name+"/onefont", func(b *testing.B) {
			var s onefont.Segmenter
			var dst []onefont.LineBreak
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				dst = s.AppendLineBreaks(dst[:0], row.text)
			}
		})
		b.Run("Line/"+row.name+"/uniseg", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				t, state := row.text, -1
				for len(t) > 0 {
					_, t, _, state = uniseg.FirstLineSegmentInString(t, state)
				}
			}
		})
		b.Run("Word/"+row.name+"/onefont", func(b *testing.B) {
			var s onefont.Segmenter
			var dst []int
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				dst = s.AppendWordBreaks(dst[:0], row.text)
			}
		})
		b.Run("Word/"+row.name+"/uniseg", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				t, state := row.text, -1
				for len(t) > 0 {
					_, t, state = uniseg.FirstWordInString(t, state)
				}
			}
		})
		b.Run("Sentence/"+row.name+"/onefont", func(b *testing.B) {
			var s onefont.Segmenter
			var dst []int
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				dst = s.AppendSentenceBreaks(dst[:0], row.text)
			}
		})
		b.Run("Sentence/"+row.name+"/uniseg", func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(row.text)))
			for b.Loop() {
				t, state := row.text, -1
				for len(t) > 0 {
					_, t, state = uniseg.FirstSentenceInString(t, state)
				}
			}
		})
	}
}
