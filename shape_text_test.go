package onefont

import (
	"errors"
	"reflect"
	"sort"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

func coverChain(t testing.TB) *FallbackChain {
	t.Helper()
	latin := mustParse(t, fonttest.Cover("ab cd.\n"))
	other := mustParse(t, fonttest.Cover("\u05d0\u05d1\u05d2\u0663\u0664\u0627\u0628"))
	return NewFallbackChain(latin, other)
}

type shapedCopy struct {
	Start, End, Font int
	Level            BidiLevel
	Dir              Direction
	Glyphs           []GlyphID
	Clusters         []int
	AdvanceX         []int32
}

func copyShaped(sr ShapedRun) shapedCopy {
	r := sr.Run
	return shapedCopy{sr.Start, sr.End, sr.Font, sr.Level, r.Direction,
		append([]GlyphID(nil), r.Glyphs...), append([]int(nil), r.Clusters...), append([]int32(nil), r.AdvanceX...)}
}

// perRun is the path a caller takes without ShapeText: bidi, then the chain's
// runs inside every bidi run, each shaped on its own, then the order of a
// right-to-left run reversed.
func perRun(t testing.TB, text string, chain *FallbackChain, dir Direction) []shapedCopy {
	t.Helper()
	var out []shapedCopy
	var b Bidi
	b.Resolve(text, dir)
	sh := NewShaper()
	for _, p := range b.Paragraphs() {
		var bruns []BidiRun
		for r := range b.Runs(p.Start, p.End) {
			bruns = append(bruns, r)
		}
		for _, br := range bruns {
			frs := chain.AppendRuns(nil, text[br.Start:br.End])
			if br.RTL() {
				for i, j := 0, len(frs)-1; i < j; i, j = i+1, j-1 {
					frs[i], frs[j] = frs[j], frs[i]
				}
			}
			d := DirectionLTR
			if br.RTL() {
				d = DirectionRTL
			}
			for _, fr := range frs {
				s, e := br.Start+fr.Start, br.Start+fr.End
				var run Run
				if err := sh.Shape(&run, text[s:e], chain.Font(fr.Font), WithDirection(d)); err != nil {
					t.Fatal(err)
				}
				offsetRun(&run, s)
				out = append(out, copyShaped(ShapedRun{s, e, fr.Font, br.Level, &run}))
			}
		}
	}
	return out
}

func TestShapeTextMatchesPerRun(t *testing.T) {
	chain := coverChain(t)
	texts := []string{
		"ab cd",
		"ab \u05d0\u05d1 \u0663\u0664 cd",
		"\u05d0\u05d1 ab \u05d2",
		"ab.\n\u05d0\u05d1\u05d2.\ncd",
		"\u0627\u0628 \u0663\u0664",
		"a\u202bb\u05d0\u202cc",
		"ab \xff\u05d0",
	}
	var sh Shaper
	for _, text := range texts {
		for _, dir := range []Direction{DirectionAuto, DirectionLTR, DirectionRTL} {
			var got []shapedCopy
			for sr, err := range sh.ShapeText(text, chain, WithDirection(dir)) {
				if err != nil {
					t.Fatalf("%q: %v", text, err)
				}
				got = append(got, copyShaped(sr))
			}
			if want := perRun(t, text, chain, dir); !reflect.DeepEqual(got, want) {
				t.Errorf("%q dir %v:\n got %+v\nwant %+v", text, dir, got, want)
			}
		}
	}
}

// Text that is all left to right comes out as ChainShapeRuns gives it.
func TestShapeTextLTRMatchesChainShapeRuns(t *testing.T) {
	chain := coverChain(t)
	text := "ab cd.ab"
	var a, b []shapedCopy
	for sr, err := range NewShaper().ShapeText(text, chain) {
		if err != nil {
			t.Fatal(err)
		}
		a = append(a, copyShaped(sr))
	}
	for sr, err := range chain.ShapeRuns(NewShaper(), text, WithDirection(DirectionLTR)) {
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, copyShaped(sr))
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("ShapeText %+v\nShapeRuns %+v", a, b)
	}
}

func TestShapeTextErrorsAndEmpty(t *testing.T) {
	chain := coverChain(t)
	n := 0
	for range ShapeText("", chain) {
		n++
	}
	if n != 0 {
		t.Errorf("empty text yielded %d", n)
	}
	for _, c := range []*FallbackChain{nil, NewFallbackChain()} {
		for _, err := range ShapeText("a", c) {
			if !errors.Is(err, ErrInvalidArgument) {
				t.Errorf("no fonts: %v", err)
			}
		}
	}
	// A nil entry that a piece falls to is an error, not a nil Run.
	nilFirst := NewFallbackChain(nil, mustParse(t, fonttest.Cover("a")))
	var failures int
	for sr, err := range ShapeText("a\u05d0", nilFirst) {
		if err != nil {
			failures++
		} else if sr.Run == nil {
			t.Fatal("nil Run without an error")
		}
	}
	if failures != 1 {
		t.Errorf("%d failures, want 1", failures)
	}
}

func shapeTextInvariants(t testing.TB, text string, chain *FallbackChain, sh *Shaper) {
	t.Helper()
	type span struct{ s, e int }
	var spans []span
	var sum []shapedCopy
	for sr, err := range sh.ShapeText(text, chain) {
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		if sr.Run == nil || sr.Start < 0 || sr.End > len(text) || sr.Start >= sr.End || sr.Font < 0 || sr.Font >= chain.Len() {
			t.Fatalf("%q: bad run %+v", text, sr)
		}
		for i, c := range sr.Run.Clusters {
			if c < sr.Start || c >= sr.End {
				t.Fatalf("%q: cluster %d of glyph %d outside [%d,%d)", text, c, i, sr.Start, sr.End)
			}
		}
		spans = append(spans, span{sr.Start, sr.End})
		sum = append(sum, copyShaped(sr))
	}
	// Pieces never overlap; characters bidi removes may fall between them.
	sort.Slice(spans, func(i, j int) bool { return spans[i].s < spans[j].s })
	for i := 1; i < len(spans); i++ {
		if spans[i].s < spans[i-1].e {
			t.Fatalf("%q: overlapping pieces %v", text, spans)
		}
	}
	var fresh []shapedCopy
	for sr, err := range NewShaper().ShapeText(text, chain) {
		if err != nil {
			t.Fatal(err)
		}
		fresh = append(fresh, copyShaped(sr))
	}
	if !reflect.DeepEqual(sum, fresh) {
		t.Fatalf("%q: reused Shaper differs from a fresh one", text)
	}
}

func FuzzShapeText(f *testing.F) {
	for _, s := range []string{"ab cd", "ab \u05d0\u05d1 \u0663\u0664 cd", "a\u202bb\u202c\u2067\u05d0", "\u0627\u0628\n.", "\xff\u05d0\xfe", "\u200d\u05d0\u200c"} {
		f.Add(s)
	}
	chain := coverChain(f)
	var sh Shaper
	f.Fuzz(func(t *testing.T, text string) {
		shapeTextInvariants(t, text, chain, &sh)
	})
}

func TestShapeTextInvariantsSeeds(t *testing.T) {
	chain := coverChain(t)
	var sh Shaper
	for _, s := range []string{"ab cd", "ab \u05d0\u05d1 \u0663\u0664 cd", "a\u202bb\u202c\u2067\u05d0", "\xff\u05d0\xfe"} {
		shapeTextInvariants(t, s, chain, &sh)
	}
}
