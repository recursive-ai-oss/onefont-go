package segment

import (
	"bufio"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/conformance"
)

// runBreakTest reads a Unicode break test file and compares every line.
// Each line lists code points with ÷ (break) or × (no break) between them.
// The line break file's leading ÷ is not an opportunity (rule LB2).
func runBreakTest(t *testing.T, file string, skipZero bool, run func(text []rune) []int) {
	f, err := os.Open(conformance.Path(t, file))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	lineNo, cases, fails := 0, 0, 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		fs := strings.Fields(line)
		if len(fs) == 0 {
			continue
		}
		var text []rune
		var want []int
		for _, f := range fs {
			switch f {
			case "÷":
				if skipZero && len(text) == 0 {
					continue
				}
				want = append(want, len(text))
			case "×":
			default:
				v, err := strconv.ParseUint(f, 16, 32)
				if err != nil {
					t.Fatalf("line %d: %v", lineNo, err)
				}
				text = append(text, rune(v))
			}
		}
		cases++
		got := run(text)
		if !slices.Equal(got, want) {
			fails++
			if fails <= 10 {
				t.Errorf("line %d %U: got %v want %v", lineNo, text, got, want)
			}
		}
	}
	t.Logf("%s: %d cases, %d failures", file, cases, fails)
	if fails > 0 {
		t.Fail()
	}
}

func TestGraphemeBreakTest(t *testing.T) {
	var s Segmenter
	runBreakTest(t, "GraphemeBreakTest.txt", false, func(text []rune) []int { return s.Graphemes(nil, text) })
}

func TestWordBreakTest(t *testing.T) {
	var s Segmenter
	runBreakTest(t, "WordBreakTest.txt", false, func(text []rune) []int { return s.Words(nil, text) })
}

func TestSentenceBreakTest(t *testing.T) {
	var s Segmenter
	runBreakTest(t, "SentenceBreakTest.txt", false, func(text []rune) []int { return s.Sentences(nil, text) })
}

func TestLineBreakTest(t *testing.T) {
	var s Segmenter
	runBreakTest(t, "LineBreakTest.txt", true, func(text []rune) []int {
		var out []int
		for _, b := range s.Lines(nil, text) {
			out = append(out, b.Pos)
		}
		return out
	})
}
