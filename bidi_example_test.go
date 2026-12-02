package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
)

// Resolve a paragraph that mixes English and Hebrew and read its levels and
// the order its characters are displayed in.
func ExampleBidi() {
	const text = "abc אבג def"
	var b onefont.Bidi
	b.Resolve(text, onefont.DirectionAuto)
	fmt.Println("paragraph level:", b.ParagraphLevel())
	fmt.Println("levels (one per rune):", b.Levels())
	fmt.Println("visual order (byte offsets):", b.VisualOrder(nil, 0, len(text)))
	// Output:
	// paragraph level: 0
	// levels (one per rune): [0 0 0 0 1 1 1 0 0 0 0]
	// visual order (byte offsets): [0 1 2 3 8 6 4 10 11 12 13]
}

// Runs groups the visual order into pieces of one direction, which is what
// a renderer shapes and draws.
func ExampleBidi_Runs() {
	text := "abc אבג def"
	b := onefont.ResolveBidi(text, onefont.DirectionAuto)
	for run := range b.Runs(0, len(text)) {
		fmt.Printf("%q rtl=%v\n", text[run.Start:run.End], run.RTL())
	}
	// Output:
	// "abc " rtl=false
	// "אבג" rtl=true
	// " def" rtl=false
}

// A right-to-left base direction puts the whole line at level 1 or above.
func ExampleBidi_Resolve_direction() {
	const text = "abc 12 אב"
	var b onefont.Bidi
	b.Resolve(text, onefont.DirectionRTL)
	fmt.Println(b.Levels())
	fmt.Println(b.VisualOrder(nil, 0, len(text)))
	// Output:
	// [2 2 2 2 2 2 1 1 1]
	// [9 7 6 0 1 2 3 4 5]
}

// Mirrored characters are drawn as their counterpart in right-to-left runs.
func ExampleBidiMirror() {
	m, ok := onefont.BidiMirror('(')
	fmt.Printf("%c %v\n", m, ok)
	_, ok = onefont.BidiMirror('a')
	fmt.Println(ok)
	// Output:
	// ) true
	// false
}
