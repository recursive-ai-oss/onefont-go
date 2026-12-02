package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
)

// Resolve a paragraph that mixes English and Hebrew and read its levels and
// the order its characters are displayed in.
func ExampleBidi() {
	var b onefont.Bidi
	b.ResolveString("abc אבג def", onefont.BidiAuto)
	fmt.Println("paragraph level:", b.ParagraphLevel())
	fmt.Println("levels:", b.Levels())
	fmt.Println("visual order:", b.VisualOrder(nil, 0, b.Len()))
	// Output:
	// paragraph level: 0
	// levels: [0 0 0 0 1 1 1 0 0 0 0]
	// visual order: [0 1 2 3 6 5 4 7 8 9 10]
}

// Runs groups the visual order into pieces of one direction, which is what
// a renderer shapes and draws.
func ExampleBidi_Runs() {
	text := "abc אבג def"
	b := onefont.ResolveBidi(text, onefont.BidiAuto)
	for run := range b.Runs(0, b.Len()) {
		fmt.Printf("%q rtl=%v\n", text[b.ByteOffset(run.Start):b.ByteOffset(run.End)], run.RTL())
	}
	// Output:
	// "abc " rtl=false
	// "אבג" rtl=true
	// " def" rtl=false
}

// A right-to-left base direction puts the whole line at level 1 or above.
func ExampleBidi_ResolveString_direction() {
	var b onefont.Bidi
	b.ResolveString("abc 12 אב", onefont.BidiRTL)
	fmt.Println(b.Levels())
	fmt.Println(b.VisualOrder(nil, 0, b.Len()))
	// Output:
	// [2 2 2 2 2 2 1 1 1]
	// [8 7 6 0 1 2 3 4 5]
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
