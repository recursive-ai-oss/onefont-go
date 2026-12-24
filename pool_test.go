package onefont

import (
	"errors"
	"strings"
	"testing"

	ft "recursiveai.org/go/onefont/internal/fonttest"
)

// alternating returns n pairs of 'A' and a Hebrew letter, each letter a bidi
// run of its own, and the same text cut into runs.
func alternating(n int) (string, []TextRun) {
	text := strings.Repeat("A\u05d0", n)
	var runs []TextRun
	for i := 0; i < len(text); i += 3 {
		runs = append(runs, TextRun{Start: i, End: i + 1}, TextRun{Start: i + 1, End: i + 3})
	}
	return text, runs
}

// The runs of one call share its budgets: a text cut into runs of one letter
// cannot ask for a fresh allowance with each.
func TestRunsOfOneCallShareTheWorkBudget(t *testing.T) {
	// 'A' tries 300 context rules of which the last one turns it into 'B'.
	const rules = 300
	set := words(rules)
	fail := 2 + 2*rules
	for range rules - 1 {
		set = append(set, words(fail)...)
	}
	set = append(set, words(fail+6)...)
	set = append(set, words(2, 0, 900, 1, 1, 0, 1)...)
	context := bytesOf(words(5, 0, 1, 8), words(1, 8, 1, 14), words(1, 1, 1), set)
	single := bytesOf(words(1, 0, 1, 8), words(1, 6, 1, 1, 1, 1))
	scripts := bytesOf(words(1), []byte("DFLT"), words(8), words(4, 0), words(0, 0xFFFF, 1, 0))
	feats := bytesOf(words(1), []byte("ccmp"), words(8), words(0, 1, 0))
	list := bytesOf(words(2, 6, 6+len(context)), context, single)
	gsub := bytesOf(words(1, 0, 10, 10+len(scripts), 10+len(scripts)+len(feats)), scripts, feats, list)
	f, err := Parse(ft.With(ft.TrueType(), ft.Table{Tag: "GSUB", Data: gsub}))
	if err != nil {
		t.Fatal(err)
	}
	if run, err := Shape("A", f); err != nil || run.Glyphs[0] != 2 {
		t.Fatal("the rule does not apply", err)
	}
	const n = 1000
	text, runs := alternating(n)
	for name, seq := range map[string]func(func(ShapedRun, error) bool){
		"ShapeText":         NewShaper().ShapeText(text, NewFallbackChain(f)),
		"ShapeRuns":         NewShaper().ShapeRuns(text, f, runs),
		"FallbackShapeRuns": NewFallbackChain(f).ShapeRuns(NewShaper(), text),
	} {
		substituted := 0
		for r, err := range seq {
			if err != nil {
				t.Fatal(err)
			}
			for _, g := range r.Run.Glyphs {
				if g == 2 {
					substituted++
				}
			}
		}
		// The fallback chain keeps a text of one font whole, so only the calls
		// that cut it run short.
		if name != "FallbackShapeRuns" && (substituted == 0 || substituted > n*3/4) {
			t.Errorf("%s: %d of %d letters substituted within one call's budget", name, substituted, n)
		}
	}
}

func TestRunsOfOneCallShareTheGrowthLimit(t *testing.T) {
	// Two lookups that each make eight glyphs of one: 64 from a letter, which
	// a run of one letter is allowed. Four make 4096, more than one call may
	// add to a text of one letter.
	seq := bytesOf(words(1, 8, 1, 14), words(1, 1, 1), words(8, 1, 1, 1, 1, 1, 1, 1, 1))
	lookup := bytesOf(words(2, 0, 1, 8), seq)
	f, err := Parse(ft.With(ft.TrueType(), ft.Table{Tag: "GSUB", Data: sharedLayoutTable(2, []int{0, 1}, lookup)}))
	if err != nil {
		t.Fatal(err)
	}
	four, err := Parse(ft.With(ft.TrueType(), ft.Table{Tag: "GSUB", Data: sharedLayoutTable(4, []int{0, 1, 2, 3}, lookup)}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Shape("A", four); !errors.Is(err, ErrLimit) {
		t.Error("4096 glyphs of a letter:", err)
	}
	if run, err := Shape("A", f); err != nil || len(run.Glyphs) != 64 {
		t.Fatal("one letter", err)
	}
	text, runs := alternating(1000)
	for name, seq := range map[string]func(func(ShapedRun, error) bool){
		"ShapeText": NewShaper().ShapeText(text, NewFallbackChain(f)),
		"ShapeRuns": NewShaper().ShapeRuns(text, f, runs),
	} {
		glyphs := 0
		var last error
		for r, err := range seq {
			if err != nil {
				last = err
			} else {
				glyphs += len(r.Run.Glyphs)
			}
		}
		if !errors.Is(last, ErrLimit) || glyphs > 20000 {
			t.Errorf("%s: %d glyphs, %v; want ErrLimit", name, glyphs, last)
		}
	}
}
