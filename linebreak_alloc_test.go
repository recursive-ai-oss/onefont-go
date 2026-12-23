package onefont

import (
	"strings"
	"testing"
)

// lineBreakTexts returns texts of every kind that takes a different path
// through line breaking, each at varying lengths, with the empty string.
func lineBreakTexts() map[string][]string {
	units := map[string]string{
		"ascii":        "The quick brown fox jumps over the lazy dog, 3.14 times (or so). ",
		"curly quotes": "\u201cHello,\u201d she said \u2014 \u2018fine\u2019\u2026 ",
		"accents":      "D\u00e9j\u00e0 vu, na\u00efve co\u00f6perate e\u0301 ",
		"cjk":          "\u65e5\u672c\u8a9e\u306e\u30c6\u30ad\u30b9\u30c8\u3067\u3059\u3002\u4e2d\u6587",
		"thai":         "\u0e20\u0e32\u0e29\u0e32\u0e44\u0e17\u0e22\u0e40\u0e1b\u0e47\u0e19\u0e20\u0e32\u0e29\u0e32\u0e17\u0e35\u0e48\u0e2a\u0e27\u0e22 ",
		"arabic":       "\u0645\u0631\u062d\u0628\u0627 \u0628\u0627\u0644\u0639\u0627\u0644\u0645 ",
		"emoji":        "hi \U0001F469\u200D\U0001F4BB \U0001F1FA\U0001F1F8 \U0001F44D\U0001F3FD ",
		"soft hyphens": "in\u00adter\u00adna\u00adtion\u00adal ",
		"hard breaks":  "one\r\ntwo\nthree\u2028",
		"invalid":      "a\xffb c ",
	}
	texts := map[string][]string{}
	for name, unit := range units {
		runes := []rune(strings.Repeat(unit, 20))
		list := []string{""}
		for n := 1; n < len(runes); n += 7 {
			list = append(list, string(runes[:n]))
		}
		texts[name] = append(list, string(runes))
	}
	return texts
}

func TestAppendLineBreaksReusedAllocatesNothing(t *testing.T) {
	for name, texts := range lineBreakTexts() {
		var seg Segmenter
		var dst []LineBreak
		pass := func() {
			for _, s := range texts {
				dst = seg.AppendLineBreaks(dst[:0], s)
			}
		}
		pass()
		if n := testing.AllocsPerRun(5, pass); n != 0 {
			t.Errorf("%s: %v allocations over %d texts", name, n, len(texts))
		}
	}
}

// A destination without room grows once, not once per doubling.
func TestAppendLineBreaksGrowsNilDestinationOnce(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector changes how slices grow")
	}
	for name, texts := range lineBreakTexts() {
		var seg Segmenter
		text := texts[len(texts)-1]
		fn := func() { seg.AppendLineBreaks(nil, text) }
		fn()
		if n := testing.AllocsPerRun(5, fn); n > 1 {
			t.Errorf("%s: %v allocations per call", name, n)
		}
	}
}

func BenchmarkAppendLineBreaksParagraphs(b *testing.B) {
	var paras []string
	words := strings.Repeat("the quick brown fox jumps over a lazy dog and runs far away ", 100)
	for i := 0; i < 2000; i++ {
		at := i % 60
		paras = append(paras, words[at:at+150])
	}
	for _, fresh := range []bool{false, true} {
		name := "reused dst"
		if fresh {
			name = "nil dst"
		}
		b.Run(name, func(b *testing.B) {
			var seg Segmenter
			var dst []LineBreak
			for _, p := range paras {
				dst = seg.AppendLineBreaks(dst[:0], p)
			}
			if len(dst) == 0 || dst[len(dst)-1].Pos != 150 {
				b.Fatal("wrong breaks")
			}
			b.ReportAllocs()
			for b.Loop() {
				for _, p := range paras {
					if fresh {
						dst = seg.AppendLineBreaks(nil, p)
					} else {
						dst = seg.AppendLineBreaks(dst[:0], p)
					}
				}
			}
		})
	}
}
