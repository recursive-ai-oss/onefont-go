package onefont

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestBidiBasics(t *testing.T) {
	var b Bidi
	b.Resolve("", DirectionAuto)
	if b.NumRunes() != 0 || len(b.Paragraphs()) != 0 || len(b.Levels()) != 0 || b.ParagraphLevel() != 0 {
		t.Errorf("empty text: len %d, %d paragraphs", b.NumRunes(), len(b.Paragraphs()))
	}

	// Each invalid byte is a rune of its own.
	b.Resolve("a\xff\xfeb", DirectionAuto)
	if b.NumRunes() != 4 || len(b.Levels()) != 4 {
		t.Errorf("invalid UTF-8: len %d", b.NumRunes())
	}

	// A paragraph separator ends a paragraph, and the next one has its own
	// direction. Paragraph bounds are bytes; levels are per rune.
	b.Resolve("abc\u2029\u05d0\u05d1", DirectionAuto)
	ps := b.Paragraphs()
	if len(ps) != 2 || ps[0].Level != 0 || ps[1].Level != 1 || ps[0].End != 6 || ps[1].Start != 6 || ps[1].End != 10 {
		t.Errorf("paragraphs = %+v", ps)
	}
	if got, want := b.Levels(), []BidiLevel{0, 0, 0, 0, 1, 1}; !slices.Equal(got, want) {
		t.Errorf("levels = %v, want %v", got, want)
	}

	// X9 removes the explicit controls; they have no level and no place in
	// the order.
	b.Resolve("a\u202bb\u202c", DirectionAuto)
	if got, want := b.Levels(), []BidiLevel{0, BidiRemoved, 2, BidiRemoved}; !slices.Equal(got, want) {
		t.Errorf("levels = %v, want %v", got, want)
	}
	if got, want := b.VisualOrder(nil, 0, len("a\u202bb\u202c")), []int{0, 4}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}

	// A line bound inside a character moves to the character's end; bounds
	// beyond the text are clamped.
	b.Resolve("\u05d0\u05d1", DirectionAuto)
	if got := b.VisualOrder(nil, 0, 1); !slices.Equal(got, []int{0}) {
		t.Errorf("order of a line ending inside a rune = %v", got)
	}
	if got := b.VisualOrder(nil, -5, 99); !slices.Equal(got, []int{2, 0}) {
		t.Errorf("order with clamped bounds = %v", got)
	}
}

func TestBidiRuns(t *testing.T) {
	// A removed character inside a run does not split it.
	text := "\u05d0\u200d\u05d1 ab"
	b := ResolveBidi(text, DirectionRTL)
	var got []BidiRun
	for r := range b.Runs(0, len(text)) {
		got = append(got, r)
	}
	want := []BidiRun{{8, 10, 2}, {0, 8, 1}}
	if !slices.Equal(got, want) {
		t.Errorf("runs = %v, want %v", got, want)
	}
}

// reuse must give what fresh state gives.
func TestBidiReuseMatchesFresh(t *testing.T) {
	texts := []string{"abc \u05d0\u05d1\u05d2 def", "", "\u05d0\u2067b\u2069c", "(\u05d0)(b)[c]", "\u202eabc\u202c1.5%", "a\u2029b\u2029"}
	var reused Bidi
	for round := 0; round < 2; round++ {
		for _, s := range texts {
			reused.Resolve(s, DirectionAuto)
			fresh := ResolveBidi(s, DirectionAuto)
			if !slices.Equal(reused.Levels(), fresh.Levels()) ||
				!slices.Equal(reused.VisualOrder(nil, 0, len(s)), fresh.VisualOrder(nil, 0, len(s))) {
				t.Errorf("%q: reused differs from fresh", s)
			}
		}
	}
}

// checkBidi verifies invariants every result must have.
func checkBidi(t testing.TB, b *Bidi) {
	t.Helper()
	n := b.NumRunes()
	end := b.byteAt(n)
	lv := b.Levels()
	if len(lv) != n {
		t.Fatalf("%d levels for %d runes", len(lv), n)
	}
	kept := 0
	for _, l := range lv {
		if l != BidiRemoved {
			kept++
			if l > 126 {
				t.Fatalf("level %d out of range", l)
			}
		}
	}
	ord := b.VisualOrder(nil, 0, end)
	if len(ord) != kept {
		t.Fatalf("order has %d entries, want %d", len(ord), kept)
	}
	seen := make([]bool, n)
	for _, off := range ord {
		i := b.runeAt(off)
		if i >= n || b.byteAt(i) != off || seen[i] || lv[i] == BidiRemoved {
			t.Fatalf("bad order entry %d", i)
		}
		seen[i] = true
	}
}

// Deep embeddings, isolates and bracket runs stay inside the algorithm's
// limits and finish quickly.
func TestBidiDeepNesting(t *testing.T) {
	cases := map[string]string{
		"embeddings": strings.Repeat("\u202b\u202a", 300) + "a" + strings.Repeat("\u202c", 300),
		"overrides":  strings.Repeat("\u202e\u202d", 300) + "ab" + strings.Repeat("\u202c", 300),
		"isolates":   strings.Repeat("\u2067\u2066", 500) + "a" + strings.Repeat("\u2069", 1000),
		"fsi":        strings.Repeat("\u2068", 1000) + "\u05d0" + strings.Repeat("\u2069", 400),
		"unmatched":  strings.Repeat("\u2069\u202c", 500) + strings.Repeat("\u2067", 500),
		"open":       strings.Repeat("(", 5000) + "\u05d0" + strings.Repeat(")", 5000),
		"mixed":      strings.Repeat("(\u05d0[", 3000) + "a" + strings.Repeat("]\u05d0)", 3000),
		"flat":       strings.Repeat("(a)", 20000),
	}
	for name, s := range cases {
		start := time.Now()
		b := ResolveBidi(s, DirectionAuto)
		checkBidi(t, b)
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s: took %v", name, d)
		}
	}

	// The deepest explicit level is 125, so the deepest resolved one is 126.
	b := ResolveBidi(strings.Repeat("\u202b\u202a", 300)+"a", DirectionLTR)
	lv := b.Levels()
	if got := lv[len(lv)-1]; got != 125 && got != 126 {
		t.Errorf("deepest level = %d", got)
	}
}

func TestBidiBracketStackLimit(t *testing.T) {
	// The bracket stack holds 63 openers; further openers stop pairing for
	// the rest of the sequence (BD16), which must not panic or hang.
	s := strings.Repeat("(", 200) + "\u05d0" + strings.Repeat(")", 200)
	checkBidi(t, ResolveBidi(s, DirectionLTR))
}

func FuzzBidi(f *testing.F) {
	for _, s := range []string{"abc \u05d0\u05d1\u05d2 def", "\u202b(\u05d0)\u202c", "\u2067a\u2069\u2068", "(a[b)c]", "1.5%\u05d0-2"} {
		f.Add(s, uint8(0))
	}
	var reused Bidi
	f.Fuzz(func(t *testing.T, s string, dir uint8) {
		d := Direction(dir % 3)
		reused.Resolve(s, d)
		checkBidi(t, &reused)
		fresh := ResolveBidi(s, d)
		if !slices.Equal(reused.Levels(), fresh.Levels()) {
			t.Fatal("reused Bidi differs from fresh")
		}
		// Runs cover every kept rune once.
		count := 0
		for r := range reused.Runs(0, len(s)) {
			for i := reused.runeAt(r.Start); i < reused.runeAt(r.End); i++ {
				if reused.Levels()[i] != BidiRemoved {
					count++
				}
			}
		}
		kept := 0
		for _, l := range reused.Levels() {
			if l != BidiRemoved {
				kept++
			}
		}
		if count != kept {
			t.Fatalf("runs cover %d runes, want %d", count, kept)
		}
	})
}
