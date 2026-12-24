package onefont

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// The tag characters are removed by rule X9, and they still belong to the
// flag wherever the flag stands.
func TestShapeTextFlagAtEnd(t *testing.T) {
	// Glyph 43 of the subset is the flag, the ligature of the seven code points.
	chain := NewFallbackChain(loadColor(t, "NotoColorEmoji-COLRv1-subset.ttf"))
	for _, text := range []string{
		england, "a " + england, england + " a", england + england,
		"\u05d0 " + england, england + " \u05d0", "a \u05d0" + england,
	} {
		var flags, bytes int
		for r, err := range ShapeText(text, chain) {
			if err != nil {
				t.Fatal(err)
			}
			bytes += r.End - r.Start
			for _, id := range r.Run.Glyphs {
				if id == 43 {
					flags++
				}
			}
		}
		if want := strings.Count(text, england); flags != want || bytes != len(text) {
			t.Errorf("%+q: %d flags of %d, runs of %d bytes of %d", text, flags, want, bytes, len(text))
		}
	}
}

func TestBidiRunsKeepRemovedCharacters(t *testing.T) {
	// a b are left to right, alef bet right to left.
	const zwj, shy, rle, pdf, lri, pdi = "\u200d", "\u00ad", "\u202b", "\u202c", "\u2066", "\u2069"
	const alef, bet = "\u05d0", "\u05d1"
	type run struct {
		text  string
		level BidiLevel
	}
	for _, c := range []struct {
		name, text string
		dir        Direction
		want       []run // in visual order
	}{
		{"joiner at end", "ab" + zwj, DirectionAuto, []run{{"ab" + zwj, 0}}},
		{"soft hyphen at end", "ab" + shy, DirectionAuto, []run{{"ab" + shy, 0}}},
		{"joiner at start", zwj + "ab", DirectionAuto, []run{{zwj + "ab", 0}}},
		{"only removed", zwj + shy + pdf, DirectionAuto, []run{{zwj + shy + pdf, 0}}},
		{"only removed, rtl", zwj + shy, DirectionRTL, []run{{zwj + shy, 1}}},
		{"rtl with joiner at end", alef + bet + zwj, DirectionAuto, []run{{alef + bet + zwj, 1}}},
		{"between directions", "ab" + shy + alef + bet, DirectionLTR, []run{{"ab" + shy, 0}, {alef + bet, 1}}},
		{"after rtl, at end", "ab " + alef + zwj, DirectionLTR, []run{{"ab ", 0}, {alef + zwj, 1}}},
		{"embedding", "a" + rle + alef + pdf, DirectionLTR, []run{{"a" + rle, 0}, {alef + pdf, 1}}},
		{"isolate", alef + lri + "ab" + pdi + zwj, DirectionRTL, []run{{pdi + zwj, 1}, {"ab", 2}, {alef + lri, 1}}},
		{"nothing before, base level", zwj + alef, DirectionLTR, []run{{zwj, 0}, {alef, 1}}},
		{"end of paragraph", "ab" + zwj + "\n" + zwj + alef, DirectionAuto, []run{{"ab" + zwj + "\n", 0}, {zwj + alef, 1}}},
	} {
		b := ResolveBidi(c.text, c.dir)
		var got []run
		for _, p := range b.Paragraphs() {
			for r := range b.Runs(p.Start, p.End) {
				got = append(got, run{c.text[r.Start:r.End], r.Level})
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: runs %+q, want %+q", c.name, got, c.want)
		}
	}
}

// For random mixes of removed and other characters and random lines, the runs
// join up and cover the line, each at one level, and show the characters in
// the order of VisualOrder.
func TestBidiRunsCoverRandomText(t *testing.T) {
	alphabet := []string{
		"a", "1", " ", "(", ")", "\t", "\n", "\u05d0", "\u0627", "\u0661", "\u0300",
		"\u200c", "\u200d", "\u00ad", "\u200b", "\U000E0067", "\U000E007F", "\U0001F3F4",
		"\u202a", "\u202b", "\u202c", "\u202d", "\u202e", "\u2066", "\u2067", "\u2068", "\u2069", "\x80",
	}
	rng := rand.New(rand.NewPCG(1, 2))
	rounds := 20000
	if testing.Short() {
		rounds = 2000
	}
	var b Bidi
	for range rounds {
		var sb strings.Builder
		for range rng.IntN(16) {
			sb.WriteString(alphabet[rng.IntN(len(alphabet))])
		}
		text := sb.String()
		b.Resolve(text, Direction(rng.IntN(3)))
		var at []int // byte offset of every rune, and the length
		for i := range text {
			at = append(at, i)
		}
		at = append(at, len(text))
		for _, p := range slices.Clone(b.Paragraphs()) {
			first, _ := slices.BinarySearch(at, p.Start)
			last, _ := slices.BinarySearch(at, p.End)
			lo := first + rng.IntN(last-first+1)
			hi := lo + rng.IntN(last-lo+1)
			if rng.IntN(2) == 0 {
				lo, hi = first, last
			}
			start, end := at[lo], at[hi]
			// The levels of section 5.2: a removed character takes the one
			// before it, else the paragraph's.
			levels := b.LineLevels(nil, start, end)
			removed := map[int]bool{}
			prev := p.Level
			for i, l := range levels {
				if l == BidiRemoved {
					removed[at[lo+i]] = true
					levels[i] = prev
				}
				prev = levels[i]
			}
			var runs []BidiRun
			var shown []int
			for r := range b.Runs(start, end) {
				runs = append(runs, r)
				var in []int
				for i := r.Start; i < r.End; {
					if !removed[i] {
						in = append(in, i)
					}
					_, n := utf8.DecodeRuneInString(text[i:])
					i += n
				}
				if r.RTL() {
					slices.Reverse(in)
				}
				shown = append(shown, in...)
			}
			if want := b.VisualOrder(nil, start, end); !slices.Equal(shown, want) {
				t.Fatalf("%+q line %d:%d: runs %v show %v, visual order %v", text, start, end, runs, shown, want)
			}
			slices.SortFunc(runs, func(x, y BidiRun) int { return x.Start - y.Start })
			next := start
			for k, r := range runs {
				if r.Start != next || r.End <= r.Start {
					t.Fatalf("%+q line %d:%d: runs %v do not join up", text, start, end, runs)
				}
				next = r.End
				from, _ := slices.BinarySearch(at, r.Start)
				to, _ := slices.BinarySearch(at, r.End)
				for i := from; i < to; i++ {
					if levels[i-lo] != r.Level {
						t.Fatalf("%+q line %d:%d: run %v holds a character of level %d", text, start, end, r, levels[i-lo])
					}
				}
				if k > 0 && runs[k-1].Level == r.Level {
					t.Fatalf("%+q line %d:%d: runs %v split one level", text, start, end, runs)
				}
			}
			if next != end {
				t.Fatalf("%+q line %d:%d: runs %v stop at %d", text, start, end, runs, next)
			}
		}
	}
}
