package onefont

import (
	"os"
	"strings"
	"testing"
)

// Benchmarks of plain Latin text with Liberation Sans, the shape of work a
// paragraph layout does: many short cells and a few long paragraphs.

func liberationFace(tb testing.TB) *Face {
	tb.Helper()
	data, err := os.ReadFile("testdata/fonts/LiberationSans-Regular.ttf")
	if err != nil {
		tb.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

func proseText(tb testing.TB) string {
	tb.Helper()
	data, err := os.ReadFile("testdata/text/prose.txt")
	if err != nil {
		tb.Fatal(err)
	}
	return string(data)
}

// proseASCII is the prose with typographic punctuation replaced by ASCII.
func proseASCII(tb testing.TB) string {
	r := strings.NewReplacer("“", "\"", "”", "\"", "‘", "'", "’", "'", "—", "--", "–", "-", "\u00a0", " ", "…", "...")
	return r.Replace(proseText(tb))
}

// prose1000 returns about n characters of the prose, cut at a space.
func proseChars(tb testing.TB, ascii bool, n int) string {
	s := proseText(tb)
	if ascii {
		s = proseASCII(tb)
	}
	s = strings.ReplaceAll(s, "\n", " ")
	rs := []rune(s)
	return string(rs[:n])
}

func BenchmarkShapeProse1000(b *testing.B) {
	f := liberationFace(b)
	text := proseChars(b, false, 1000)
	for _, tc := range []struct {
		name string
		opts []ShapeOption
	}{
		{"default", []ShapeOption{WithDirection(DirectionLTR)}},
		{"lang", []ShapeOption{WithDirection(DirectionLTR), WithLanguage("en")}},
		{"nokern", []ShapeOption{WithDirection(DirectionLTR), WithFeatures(Feature{MakeTag("kern"), 0})}},
	} {
		b.Run(tc.name, func(b *testing.B) { benchShape(b, f, text, tc.opts...) })
	}
}

func BenchmarkShapeCell(b *testing.B) {
	f := liberationFace(b)
	cells := []string{"Invoice 2024-0117", "Quantity", "Net revenue (EUR)", "Alexandra Whitfield", "1,234,567.89", "Total", "Q3 2024 forecast", "Pending approval"}
	s := NewShaper()
	var run Run
	opt := WithDirection(DirectionLTR)
	for _, c := range cells {
		if err := s.Shape(&run, c, f, opt); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	chars := 0
	for _, c := range cells {
		chars += len(c)
	}
	b.SetBytes(int64(chars))
	for b.Loop() {
		for _, c := range cells {
			s.Shape(&run, c, f, opt)
		}
	}
	b.ReportMetric(float64(len(cells)), "cells/op")
}

func BenchmarkLineBreaksASCII1000(b *testing.B) {
	text := proseChars(b, true, 1000)
	var seg Segmenter
	var dst []LineBreak
	dst = seg.AppendLineBreaks(dst[:0], text)
	b.ReportAllocs()
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		dst = seg.AppendLineBreaks(dst[:0], text)
	}
	b.ReportMetric(float64(len(dst)), "breaks/op")
}

func BenchmarkFallbackRuns(b *testing.B) {
	f := liberationFace(b)
	text := proseChars(b, true, 1000)
	for _, n := range []int{1, 2} {
		fonts := make([]Font, n)
		for i := range fonts {
			fonts[i] = f
		}
		chain := NewFallbackChain(fonts...)
		b.Run(map[int]string{1: "one", 2: "two"}[n], func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(text)))
			runs := 0
			for b.Loop() {
				runs = 0
				for range chain.Runs(text) {
					runs++
				}
			}
			b.ReportMetric(float64(runs), "runs/op")
		})
	}
}

// BenchmarkReportMix is a page-sized mix of what a report layout asks for:
// many short table cells and two paragraphs, each shaped and the paragraphs
// broken into lines. Fifty iterations stand for fifty pages.
func BenchmarkReportMix(b *testing.B) {
	f := liberationFace(b)
	para := []string{proseChars(b, true, 600), proseChars(b, false, 450)}
	cells := make([]string, 0, 60)
	for i := range 60 {
		cells = append(cells, []string{"Invoice 2024-0117", "Quantity", "Net revenue (EUR)", "1,234,567.89", "Total", "Pending approval", "Alexandra Whitfield", "12.5%"}[i%8])
	}
	s := NewShaper()
	var seg Segmenter
	var run Run
	var brk []LineBreak
	opt := WithDirection(DirectionLTR)
	page := func() {
		for _, c := range cells {
			s.Shape(&run, c, f, opt)
		}
		for _, p := range para {
			s.Shape(&run, p, f, opt)
			brk = seg.AppendLineBreaks(brk[:0], p)
		}
	}
	page()
	b.ReportAllocs()
	for b.Loop() {
		for range 50 {
			page()
		}
	}
}

func BenchmarkParseLiberation(b *testing.B) {
	data, err := os.ReadFile("testdata/fonts/LiberationSans-Regular.ttf")
	if err != nil {
		b.Fatal(err)
	}
	if f, err := Parse(data); err != nil || f.GlyphIndex('A') == 0 {
		b.Fatal("parse", err)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		Parse(data)
	}
}

// BenchmarkColdStart is what a program that makes one page pays once: parse
// the font, and shape the first line with a new Shaper (plan, caches).
func BenchmarkColdStart(b *testing.B) {
	data, err := os.ReadFile("testdata/fonts/LiberationSans-Regular.ttf")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	var run Run
	for b.Loop() {
		f, err := Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		s := NewShaper()
		if err := s.Shape(&run, "Invoice 2024-0117: net revenue (EUR)", f, WithDirection(DirectionLTR)); err != nil {
			b.Fatal(err)
		}
	}
}
