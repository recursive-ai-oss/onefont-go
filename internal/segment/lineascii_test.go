package segment

import (
	"math/rand"
	"slices"
	"testing"
)

func isASCIIRunes(r []rune) bool {
	for _, c := range r {
		if c >= 0x80 {
			return false
		}
	}
	return true
}

// LinesASCII must give what Lines gives. The Unicode test file's ASCII lines
// are also compared with the expected breaks.
func TestLinesASCIIConformance(t *testing.T) {
	var s Segmenter
	n := 0
	runBreakTest(t, "LineBreakTest.txt", true, func(text []rune) []int {
		want := s.Lines(nil, text)
		if isASCIIRunes(text) {
			n++
			if got := s.LinesASCII(nil, string(text)); !slices.Equal(got, want) {
				t.Errorf("%U: LinesASCII %v, Lines %v", text, got, want)
			}
		}
		var out []int
		for _, b := range want {
			out = append(out, b.Pos)
		}
		return out
	})
	t.Logf("%d ASCII lines compared", n)
}

func TestLinesASCIIRandom(t *testing.T) {
	var s Segmenter
	rng := rand.New(rand.NewSource(7))
	alphabets := []string{
		"abcdefghijklmnopqrstuvwxyz ",
		"ab AB12 ,.;:!?()[]{}\"'-/\\%$#@&*+=<>_|~`^",
		"\x00\x01\x08\t\n\x0b\x0c\r\x0e\x1f\x7f a1-(\"'.,/ ",
		"0123456789.,%$()-+/ aA\"'",
		"\r\n ab\n\r\t-",
	}
	iters := 20000
	if testing.Short() {
		iters = 2000
	}
	for i := 0; i < iters; i++ {
		al := alphabets[rng.Intn(len(alphabets))]
		b := make([]byte, rng.Intn(80))
		for j := range b {
			b[j] = al[rng.Intn(len(al))]
		}
		text := string(b)
		want := s.Lines(nil, []rune(text))
		if got := s.LinesASCII(nil, text); !slices.Equal(got, want) {
			t.Fatalf("%q: LinesASCII %v, Lines %v", text, got, want)
		}
	}
	// Every pair and triple of ASCII characters.
	for a := 0; a < 128; a++ {
		for b := 0; b < 128; b++ {
			for _, c := range []string{"", "a", " ", "1", "(", "\"", "-"} {
				text := string([]byte{byte(a), byte(b)}) + c
				want := s.Lines(nil, []rune(text))
				if got := s.LinesASCII(nil, text); !slices.Equal(got, want) {
					t.Fatalf("%q: LinesASCII %v, Lines %v", text, got, want)
				}
			}
		}
	}
}
