package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
)

type letters string

func (l letters) GlyphIndex(r rune) onefont.GlyphID {
	for _, c := range l {
		if c == r {
			return 1
		}
	}
	return 0
}

// Each cluster takes the first font that has its first code point; the text
// is cut into runs of one font. In practice the fonts are *Face values.
func ExampleFontRuns() {
	text := "abXYab"
	for r := range onefont.FontRuns(text, letters("ab"), letters("XY")) {
		fmt.Printf("%q font %d\n", text[r.Start:r.End], r.Font)
	}
	// Output:
	// "ab" font 0
	// "XY" font 1
	// "ab" font 0
}
