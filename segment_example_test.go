package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
)

// Offsets are bytes of the string, so a boundary never splits a character.
func ExampleGraphemeBreaks() {
	for b := range onefont.GraphemeBreaks("e\u0301a🇩🇪") {
		fmt.Print(b, " ")
	}
	fmt.Println()
	// Output:
	// 0 3 4 12
}

func ExampleGraphemes() {
	for g := range onefont.Graphemes("👨‍👩‍👧x") {
		fmt.Printf("%d runes\n", len([]rune(g)))
	}
	// Output:
	// 5 runes
	// 1 runes
}

func ExampleWords() {
	for w := range onefont.Words("Can't stop, 3.5 times!") {
		fmt.Printf("%q ", w)
	}
	fmt.Println()
	// Output:
	// "Can't" " " "stop" "," " " "3.5" " " "times" "!"
}

func ExampleSentences() {
	for s := range onefont.Sentences("Hello there. How are you? Fine!") {
		fmt.Printf("%q\n", s)
	}
	// Output:
	// "Hello there. "
	// "How are you? "
	// "Fine!"
}

// A line break opportunity says where a line may end; a mandatory one says
// where it must.
func ExampleLineBreaks() {
	for b := range onefont.LineBreaks("A long-ish line.\nNext") {
		fmt.Printf("%d mandatory=%v\n", b.Pos, b.Mandatory)
	}
	// Output:
	// 2 mandatory=false
	// 7 mandatory=false
	// 11 mandatory=false
	// 17 mandatory=true
	// 21 mandatory=false
}

func ExampleLines() {
	for line, forced := range onefont.Lines("one two\nthree") {
		fmt.Printf("%q %v\n", line, forced)
	}
	// Output:
	// "one " false
	// "two\n" true
	// "three" false
}

// A Segmenter reused across texts allocates only while its buffers grow.
func ExampleSegmenter() {
	var s onefont.Segmenter
	var breaks []int
	for _, text := range []string{"ab cd", "x y"} {
		breaks = s.AppendWordBreaks(breaks[:0], text)
		fmt.Println(breaks)
	}
	// Output:
	// [0 2 3 5]
	// [0 1 2 3]
}
