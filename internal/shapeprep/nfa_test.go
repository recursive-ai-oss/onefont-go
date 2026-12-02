package shapeprep

import (
	"math/rand"
	"regexp"
	"testing"
)

// TestNFAMatchesRegexp checks the grammar matcher against package regexp's
// leftmost-longest match, for every pattern of every grammar, on random
// strings over the letters the pattern itself uses.
func TestNFAMatchesRegexp(t *testing.T) {
	grammars := map[string]*grammar{
		"indic": indicGrammar, "khmer": khmerGrammar, "myanmar": myanmarGrammar,
		"tibetan": tibetanGrammar, "use": useGrammar,
	}
	rng := rand.New(rand.NewSource(1))
	var s nfaScratch
	for name, g := range grammars {
		for pi, pat := range g.pats {
			re := regexp.MustCompile(`^(?:` + pat + `)`)
			re.Longest()
			// The alphabet: every byte that appears as a letter in the pattern.
			var alpha []byte
			seen := map[byte]bool{}
			for i := 0; i < len(pat); i++ {
				if c := pat[i]; (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') && !seen[c] {
					seen[c] = true
					alpha = append(alpha, c)
				}
			}
			for range 3000 {
				text := make([]byte, rng.Intn(14))
				for i := range text {
					text[i] = alpha[rng.Intn(len(alpha))]
				}
				want := -1
				if loc := re.FindIndex(text); loc != nil {
					want = loc[1]
				}
				if got := g.progs[pi].longest(text, &s); got != want {
					t.Fatalf("%s pattern %d %q on %q: got %d, want %d", name, pi, pat, text, got, want)
				}
			}
		}
	}
}

func TestNFASyntax(t *testing.T) {
	cases := []struct {
		pat, text string
		want      int
	}{
		{`a`, "ab", 1}, {`a`, "b", -1}, {`a*`, "b", 0}, {`a+b`, "aaab", 4}, {`(?:ab|a)c?`, "abc", 3},
		{`a|b|c`, "c", 1}, {`(?:a|bc|)d`, "bcd", 3}, {`[ab]+`, "abba", 4}, {`(?:ab)*`, "ababa", 4},
	}
	var s nfaScratch
	for _, c := range cases {
		if got := compileNFA(c.pat).longest([]byte(c.text), &s); got != c.want {
			t.Errorf("%q on %q: got %d, want %d", c.pat, c.text, got, c.want)
		}
	}
}
