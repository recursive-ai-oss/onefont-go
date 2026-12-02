package onefont_test

import (
	"fmt"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/fonttest"
)

// ShapeRuns shapes a paragraph run by run, as a layout engine does after
// bidi analysis. Clusters count bytes of the whole text.
func ExampleShaper_ShapeRuns() {
	face, _ := onefont.Parse(fonttest.TrueType())
	text := "AB BA"
	runs := []onefont.TextRun{
		{Start: 0, End: 2, Direction: onefont.DirectionLTR},
		{Start: 2, End: 5, Direction: onefont.DirectionLTR},
	}
	for run, err := range onefont.NewShaper().ShapeRuns(text, face, runs) {
		if err != nil {
			panic(err)
		}
		fmt.Println(run.Start, run.Run.Glyphs, run.Run.Clusters)
	}
	// Output:
	// 0 [1 2] [0 1]
	// 2 [0 2 1] [2 3 4]
}

// A run of digits and spaces has no script of its own; it takes the one
// the run before it was shaped with, or the one WithDefaultScript names.
func ExampleWithDefaultScript() {
	face, _ := onefont.Parse(fonttest.TrueType())
	run, _ := onefont.Shape("12", face, onefont.WithDefaultScript("Arab"))
	fmt.Println(run.Script)
	run, _ = onefont.Shape("12", face)
	fmt.Println(run.Script)
	// Output:
	// Arab
	// Zyyy
}

// WithOrigins reports the character each glyph came from, whatever the
// shaper did to the glyph order and clusters.
func ExampleWithOrigins() {
	face, _ := onefont.Parse(fonttest.TrueType())
	run, _ := onefont.Shape("A\u00e9B", face, onefont.WithOrigins())
	fmt.Println(run.Origins)
	// Output: [0 1 3]
}
