package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/fonttest"
)

func ExampleKerning() {
	face, err := onefont.Parse(fonttest.TrueType())
	if err != nil {
		panic(err)
	}
	// The test font kerns glyphs 1 and 2 by -30 in its legacy kern table; the
	// shaper puts the left half of such a value into the left advance.
	fmt.Println(onefont.Kerning(face, 1, 2), onefont.Kerning(face, 2, 1))
	// Output: -15 0
}

func ExamplePath_Bounds() {
	var p onefont.Path
	p.MoveTo(0, 0)
	p.QuadTo(50, 100, 100, 0)
	p.Close()
	tight, control := p.Bounds()
	fmt.Println(tight, control)

	// Mirror the outline left to right and move it into positive x.
	p.Transform(onefont.Affine{A: -1, D: 1, E: 100})
	tight, _ = p.Bounds()
	fmt.Println(tight)
	// Output:
	// {0 0 100 50} {0 0 100 100}
	// {0 0 100 50}
}

func ExampleFace_InstanceNamed() {
	face, err := onefont.Parse(fonttest.VariableTrueType(true))
	if err != nil {
		panic(err)
	}
	in, ok, err := face.InstanceNamed("bold") // case is ignored
	if err != nil || !ok {
		panic("no such instance")
	}
	for _, v := range in.Variations() {
		fmt.Println(v.Tag, v.Value)
	}
	// Output: wght 700
}

func ExampleJoiningTypeOf() {
	for _, r := range []rune{'\u0628', '\u0627', '\u064B', 'a'} {
		fmt.Printf("%U %v\n", r, onefont.JoiningTypeOf(r))
	}
	// Output:
	// U+0628 D
	// U+0627 R
	// U+064B T
	// U+0061 U
}

func ExampleIsSyllableScript() {
	fmt.Println(onefont.IsSyllableScript('क'), onefont.IsSyllableScript('ก'), onefont.IsEastAsianWide('あ'))
	// Output: true false true
}

func ExampleSegmenter_NextWordBreak() {
	var s onefont.Segmenter
	text := "Hi there."
	for i := 0; i < len(text); i = s.NextWordBreak(text, i) {
		fmt.Printf("%d ", i)
	}
	fmt.Println(s.NextSentenceBreak(text, 0))
	// Output: 0 2 3 8 9
}
