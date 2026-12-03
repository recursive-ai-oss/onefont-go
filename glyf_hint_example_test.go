package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/fonttest"
)

// A hinting engine starts from the glyph's points, its phantom points and its
// program, and from the font's programs and control values.
func ExampleFace_GlyphDescription() {
	face, err := onefont.Parse(fonttest.TrueType())
	if err != nil {
		fmt.Println(err)
		return
	}
	d, err := face.GlyphDescription(4) // a composite of two components
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("points:", len(d.Points), "contours:", d.Ends)
	for _, c := range d.Components {
		fmt.Println("component glyph", c.Glyph, "points", c.FirstPoint, "to", c.FirstPoint+c.NumPoints-1)
	}
	fmt.Println("instructions:", len(d.Instructions), "bytes; control values:", len(face.Hinting().ControlValues))
	// Output:
	// points: 7 contours: [3 6]
	// component glyph 1 points 0 to 3
	// component glyph 2 points 4 to 6
	// instructions: 0 bytes; control values: 0
}
