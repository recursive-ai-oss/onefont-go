package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/fonttest"
)

// Shape needs only a font and a text: the script and direction come from the
// text, and the glyphs come back left to right.
func ExampleShape() {
	face, err := onefont.Parse(fonttest.TrueType())
	if err != nil {
		panic(err)
	}
	run, err := onefont.Shape("AB", face)
	if err != nil {
		panic(err)
	}
	for _, g := range run.All() {
		fmt.Println("glyph", g.Glyph, "cluster", g.Cluster)
	}
	fmt.Println(run.Script, run.Direction == onefont.DirectionLTR)
	// Output:
	// glyph 1 cluster 0
	// glyph 2 cluster 1
	// Latn true
}

// A right-to-left run comes back in visual order, so the glyphs read left to
// right and the clusters count down.
func ExampleWithDirection() {
	face, _ := onefont.Parse(fonttest.TrueType())
	run, _ := onefont.Shape("AB", face, onefont.WithDirection(onefont.DirectionRTL))
	fmt.Println(run.Glyphs, run.Clusters)
	// Output: [2 1] [1 0]
}

// Feature settings use the notation of hb-shape: "liga" turns a feature on,
// "-kern" turns it off, "salt=2" picks the second alternate.
func ExampleParseFeature() {
	for _, s := range []string{"liga", "-kern", "salt=2"} {
		f, err := onefont.ParseFeature(s)
		fmt.Println(f.Tag, f.Value, err)
	}
	// Output:
	// liga 1 <nil>
	// kern 0 <nil>
	// salt 2 <nil>
}

// A Shaper keeps its buffers and lookup plans between calls, so shaping many
// texts with it into one Run allocates nothing once the buffers have grown.
func ExampleShaper_Shape() {
	face, _ := onefont.Parse(fonttest.TrueType())
	shaper := onefont.NewShaper()
	var run onefont.Run
	for _, text := range []string{"AB", "BA", "A"} {
		if err := shaper.Shape(&run, text, face); err != nil {
			panic(err)
		}
		fmt.Println(text, run.Glyphs)
	}
	// Output:
	// AB [1 2]
	// BA [2 1]
	// A [1]
}

// A variable font is shaped at an instance, which gives the advances of its
// design.
func ExampleInstance_shape() {
	face, _ := onefont.Parse(fonttest.VariableTrueType(true))
	inst, err := face.Instance(onefont.Variation{Tag: onefont.MakeTag("wght"), Value: 900})
	if err != nil {
		panic(err)
	}
	run, err := onefont.Shape("A", inst)
	fmt.Println(run.Len(), err)
	// Output: 1 <nil>
}

// FallbackChain.ShapeRuns shapes each run with the font the chain chose for
// it. Clusters are offsets into the whole text.
func ExampleFallbackChain_ShapeRuns() {
	a, _ := onefont.Parse(fonttest.TrueType())
	chain := onefont.NewFallbackChain(a)
	for fr, run := range chain.ShapeRuns(onefont.NewShaper(), "AB") {
		fmt.Println(fr.Start, fr.End, fr.Font, run.Glyphs)
	}
	// Output: 0 2 0 [1 2]
}
