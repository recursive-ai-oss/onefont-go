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
// it, in text order and without bidi. Clusters are offsets into the whole
// text.
func ExampleFallbackChain_ShapeRuns() {
	latin, _ := onefont.Parse(fonttest.Cover("ab"))
	symbols, _ := onefont.Parse(fonttest.Cover("XY"))
	chain := onefont.NewFallbackChain(latin, symbols)
	for run, err := range chain.ShapeRuns(onefont.NewShaper(), "abXY") {
		if err != nil {
			panic(err)
		}
		fmt.Println(run.Start, run.End, run.Font, run.Run.Glyphs, run.Run.Clusters)
	}
	// Output:
	// 0 2 0 [1 2] [0 1]
	// 2 4 1 [1 2] [2 3]
}

// ShapeText is the call for text of any mix of directions: it resolves bidi,
// cuts each bidi run by font, shapes every piece with its own font in its
// own direction, and yields the pieces in the order they are displayed. Here
// Hebrew and Arabic-Indic digits fall back to a second font, and the digits
// keep their reading order inside the right-to-left run.
func ExampleShaper_ShapeText() {
	latin, _ := onefont.Parse(fonttest.Cover("ab cd"))
	other, _ := onefont.Parse(fonttest.Cover("\u05d0\u05d1\u0663\u0664"))
	chain := onefont.NewFallbackChain(latin, other)
	text := "ab \u05d0\u05d1 \u0663\u0664 cd"
	shaper := onefont.NewShaper()
	for sr, err := range shaper.ShapeText(text, chain) {
		if err != nil {
			panic(err)
		}
		fmt.Printf("%q font=%d level=%d %v glyphs=%v clusters=%v\n",
			text[sr.Start:sr.End], sr.Font, sr.Level, sr.Run.Direction, sr.Run.Glyphs, sr.Run.Clusters)
	}
	// Output:
	// "ab " font=0 level=0 ltr glyphs=[1 2 3] clusters=[0 1 2]
	// "٣٤" font=1 level=2 ltr glyphs=[3 4] clusters=[8 10]
	// " " font=0 level=1 rtl glyphs=[3] clusters=[7]
	// "אב" font=1 level=1 rtl glyphs=[2 1] clusters=[5 3]
	// " cd" font=0 level=0 ltr glyphs=[3 4 5] clusters=[12 13 14]
}

// The package-level ShapeText does the same on a pooled Shaper.
func ExampleShapeText() {
	latin, _ := onefont.Parse(fonttest.Cover("ab"))
	chain := onefont.NewFallbackChain(latin)
	for sr, err := range onefont.ShapeText("ab", chain) {
		fmt.Println(sr.Start, sr.End, sr.Level, sr.Run.Glyphs, err)
	}
	// Output: 0 2 0 [1 2] <nil>
}
