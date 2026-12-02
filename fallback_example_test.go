package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/fonttest"
)

// Each cluster takes the first font that has its first code point; the text
// is cut into runs of one font.
func ExampleFontRuns() {
	latin, _ := onefont.Parse(fonttest.Cover("ab"))
	symbols, _ := onefont.Parse(fonttest.Cover("XY"))
	text := "abXYab"
	for r := range onefont.FontRuns(text, latin, symbols) {
		fmt.Printf("%q font %d\n", text[r.Start:r.End], r.Font)
	}
	// Output:
	// "ab" font 0
	// "XY" font 1
	// "ab" font 0
}

// A chain mixes faces and instances of variable faces freely: both are Fonts.
func ExampleNewFallbackChain() {
	base, _ := onefont.Parse(fonttest.VariableTrueType(true))
	bold, _ := base.InstanceNamed("Bold")
	other, _ := onefont.Parse(fonttest.Cover("\u05d0\u05d1"))
	chain := onefont.NewFallbackChain(bold, other)
	fmt.Println(chain.Len(), chain.Font(0) == onefont.Font(bold))
	// Output: 2 true
}
