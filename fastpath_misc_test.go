package onefont

import (
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/conformance"
	"recursiveai.org/go/onefont/internal/fonttest"
)

func asciiTexts(t testing.TB) []string {
	texts := []string{"", " ", "a", "a b", "\r\n", "a\r\nb", "\r", "\n\r", "a\rb\nc", "x\x00y", "tab\there", "\x7f", "(a) “b” -c", "1,234.50 USD", "a-b c/d e\u00adf"}
	prose := proseASCII(t)
	texts = append(texts, prose)
	texts = append(texts, strings.Split(prose, "\n")...)
	rng := rand.New(rand.NewSource(5))
	alphabets := []string{
		"abcdefghijklmnopqrstuvwxyz ABC",
		"ab AB12 ,.;:!?()[]{}\"'-/\\%$#@&*+=<>_|~`^",
		"\x00\x01\x08\t\n\x0b\x0c\r\x0e\x1f\x7f a1-(\"'.,/ ",
		"a b\r\n",
	}
	for i := 0; i < 3000; i++ {
		al := alphabets[rng.Intn(len(alphabets))]
		b := make([]byte, rng.Intn(100))
		for j := range b {
			b[j] = al[rng.Intn(len(al))]
		}
		texts = append(texts, string(b))
	}
	return texts
}

// AppendLineBreaks takes a shorter way for ASCII text; it must give the
// breaks the general path gives.
func TestAppendLineBreaksASCIIEqualsGeneral(t *testing.T) {
	var fast, full Segmenter
	full.noASCII = true
	texts := asciiTexts(t)
	// Mixed text, which takes the general path in both.
	texts = append(texts, proseText(t), "ascii and ünïcode mixed", "ก ข ค", "a\u00a0b\u200bc")
	for _, text := range texts {
		a := fast.AppendLineBreaks(nil, text)
		b := full.AppendLineBreaks(nil, text)
		if !slices.Equal(a, b) {
			t.Fatalf("%q:\n fast %v\n full %v", text, a, b)
		}
		// Appending after existing entries keeps them.
		pre := []LineBreak{{Pos: -1}}
		if c := fast.AppendLineBreaks(pre, text); len(c) != len(a)+1 || c[0].Pos != -1 || !slices.Equal(c[1:], a) {
			t.Fatalf("%q: append: %v", text, c)
		}
	}
}

// Every line of the Unicode line break test that is ASCII goes through the
// public call.
func TestAppendLineBreaksASCIIConformance(t *testing.T) {
	path := conformance.Path(t, "LineBreakTest.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var seg Segmenter
	n := 0
	for _, line := range strings.Split(string(data), "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		var text []rune
		var want []int
		ascii := true
		for _, f := range strings.Fields(line) {
			switch f {
			case "÷":
				if len(text) > 0 {
					want = append(want, len(text))
				}
			case "×":
			default:
				var v rune
				for _, c := range f {
					v = v*16 + rune(strings.IndexRune("0123456789ABCDEF", c))
				}
				if v >= 0x80 {
					ascii = false
				}
				text = append(text, v)
			}
		}
		if !ascii || len(text) == 0 {
			continue
		}
		n++
		var got []int
		for _, b := range seg.AppendLineBreaks(nil, string(text)) {
			got = append(got, b.Pos)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%U: got %v want %v", text, got, want)
		}
	}
	t.Logf("%d ASCII lines", n)
}

func fallbackChains(t testing.TB) map[string]*FallbackChain {
	lib := liberationFace(t)
	syn := mustParse(t, fonttest.TrueType())
	chains := map[string]*FallbackChain{
		"none":       NewFallbackChain(),
		"one":        NewFallbackChain(lib),
		"one-nil":    NewFallbackChain(nil),
		"two":        NewFallbackChain(syn, lib),
		"two-rev":    NewFallbackChain(lib, syn),
		"nil-first":  NewFallbackChain(nil, lib),
		"emoji-two":  NewFallbackChain(syn, lib).WithEmojiPresentation(),
		"emoji-one":  NewFallbackChain(lib).WithEmojiPresentation(),
		"three-same": NewFallbackChain(syn, lib, syn),
	}
	return chains
}

func TestFallbackRunsShortcutsEqualGeneral(t *testing.T) {
	texts := asciiTexts(t)
	texts = append(texts, proseText(t), "mixed Привет text", "日本語", "e\u0301x", "a\u200db", "👍🏽 x", "🇩🇪🇫🇷", "x\ufe0fy", "\xff\xfe", "ünï")
	for name, c := range fallbackChains(t) {
		ref := &FallbackChain{fonts: c.fonts, emoji: c.emoji, color: c.color, noShortcut: true}
		for _, text := range texts {
			want := ref.AppendRuns(nil, text)
			if got := c.AppendRuns(nil, text); !slices.Equal(got, want) {
				t.Fatalf("%s %q: AppendRuns\n got  %v\n want %v", name, text, got, want)
			}
			var viaRuns []FontRun
			for r := range c.Runs(text) {
				viaRuns = append(viaRuns, r)
			}
			if !slices.Equal(viaRuns, want) {
				t.Fatalf("%s %q: Runs\n got  %v\n want %v", name, text, viaRuns, want)
			}
		}
	}
}

// Runs stops when the caller stops, and a second iteration starts afresh.
func TestFallbackRunsStopsEarly(t *testing.T) {
	lib, syn := liberationFace(t), mustParse(t, fonttest.TrueType())
	c := NewFallbackChain(syn, lib)
	text := "ABC abc 123 xyz"
	var all []FontRun
	for r := range c.Runs(text) {
		all = append(all, r)
	}
	n := 0
	for range c.Runs(text) {
		n++
		break
	}
	var again []FontRun
	for r := range c.Runs(text) {
		again = append(again, r)
	}
	if n != 1 || !slices.Equal(all, again) || len(all) < 2 {
		t.Fatalf("runs %v then %v after stopping at %d", all, again, n)
	}
}

// FuzzLineBreaksFast compares AppendLineBreaks with its general path on
// arbitrary text, and FallbackChain.AppendRuns with its general path.
func FuzzLineBreaksFast(f *testing.F) {
	for _, s := range []string{"", "a b", "a\r\nb c", "(a) -b", "1,234.50", "x\x00y\x7f", "ascii ünï mixed", "ก ข", "a\u200db", "\xff"} {
		f.Add(s)
	}
	lib, syn := liberationFace(f), mustParse(f, fonttest.TrueType())
	chain := NewFallbackChain(syn, lib)
	ref := &FallbackChain{fonts: chain.fonts, noShortcut: true}
	var fast, full Segmenter
	full.noASCII = true
	f.Fuzz(func(t *testing.T, text string) {
		a := fast.AppendLineBreaks(nil, text)
		b := full.AppendLineBreaks(nil, text)
		if !slices.Equal(a, b) {
			t.Fatalf("%q:\n fast %v\n full %v", text, a, b)
		}
		if r, w := chain.AppendRuns(nil, text), ref.AppendRuns(nil, text); !slices.Equal(r, w) {
			t.Fatalf("%q: runs\n fast %v\n full %v", text, r, w)
		}
	})
}

// Shaping, line breaking and fallback runs into reused buffers allocate
// nothing once the buffers have grown, on the fast paths and the general ones.
func TestFastPathsAllocateNothing(t *testing.T) {
	f := liberationFace(t)
	text := proseChars(t, true, 400)
	curly := proseChars(t, false, 400)
	s := NewShaper()
	var run Run
	var seg Segmenter
	var brk []LineBreak
	chain := NewFallbackChain(f, mustParse(t, fonttest.TrueType()))
	var runs []FontRun
	for name, fn := range map[string]func(){
		"shape":       func() { s.Shape(&run, text, f, WithDirection(DirectionLTR)) },
		"shape curly": func() { s.Shape(&run, curly, f, WithDirection(DirectionLTR), WithLanguage("en")) },
		"shape rtl":   func() { s.Shape(&run, text, f, WithDirection(DirectionRTL)) },
		"shape marks": func() { s.Shape(&run, "e\u0301 a\u0308", f) },
		"line breaks": func() { brk = seg.AppendLineBreaks(brk[:0], text) },
		"line mixed":  func() { brk = seg.AppendLineBreaks(brk[:0], curly) },
		"append runs": func() { runs = chain.AppendRuns(runs[:0], text) },
		"iterate runs": func() {
			for range chain.Runs(text) {
			}
		},
	} {
		if raceEnabled && name == "iterate runs" {
			continue // sync.Pool drops items at random under the race detector
		}
		fn()
		if n := testing.AllocsPerRun(20, fn); n != 0 {
			t.Errorf("%s: %v allocations per call", name, n)
		}
	}
}
