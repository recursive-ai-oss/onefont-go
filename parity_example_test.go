package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/fonttest"
)

func ExampleFace_Kerning() {
	face, err := onefont.Parse(fonttest.TrueType())
	if err != nil {
		panic(err)
	}
	// The test font kerns glyphs 1 and 2 by -30 in its legacy kern table; the
	// shaper puts the left half of such a value into the left advance.
	fmt.Println(face.Kerning(1, 2), face.Kerning(2, 1))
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
	p.Transform(onefont.Translate(100, 0).Mul(onefont.Scale(-1, 1)))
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
	in, err := face.InstanceNamed("bold") // case is ignored
	if err != nil {
		panic(err)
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

// Outlines are y up. A y-down canvas wants the outline scaled and flipped,
// which is Scale(s, -s); Mul composes maps, applying the right one first.
func ExampleScale() {
	var p onefont.Path
	p.MoveTo(0, 0)
	p.LineTo(100, 700)
	p.Close()
	// Scale to 10 pixels per 1000 units, flip, then move the baseline to y=8.
	p.Transform(onefont.Translate(0, 8).Mul(onefont.Scale(0.01, -0.01)))
	for s := range p.All() {
		fmt.Println(s.Kind, s.Pts[0])
	}
	// Output:
	// move {0 8}
	// line {1 1}
	// close {0 0}
}
