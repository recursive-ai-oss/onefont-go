package onefont_test

import (
	"fmt"
	"os"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/fonttest"
)

func loadEmoji(name string) *onefont.Face {
	data, err := os.ReadFile("testdata/color/" + name)
	if err != nil {
		panic(err)
	}
	face, err := onefont.Parse(data)
	if err != nil {
		panic(err)
	}
	return face
}

// Walk a COLR version 1 paint graph in painting order.
func ExampleColors_Walk() {
	face := loadEmoji("NotoColorEmoji-COLRv1-subset.ttf")
	colors := face.Colors()
	root, _ := colors.Root(face.GlyphIndex('\U0001F600'))
	counts := map[onefont.PaintKind]int{}
	colors.Walk(root, func(depth int, p onefont.Paint) bool {
		counts[p.Kind]++
		return true
	})
	fmt.Println("layers", counts[onefont.PaintColrLayers], "glyphs", counts[onefont.PaintGlyph],
		"solid", counts[onefont.PaintSolid], "radial", counts[onefont.PaintRadialGradient])
	box, _ := colors.ClipBox(face.GlyphIndex('\U0001F600'))
	fmt.Println(box.MinX, box.MinY, box.MaxX, box.MaxY)
	// Output:
	// layers 1 glyphs 10 solid 9 radial 1
	// 64 -192 1184 896
}

func ExampleFace_AppendPalette() {
	face := loadEmoji("NotoColorEmoji-COLRv1-subset.ttf")
	palette, _ := face.AppendPalette(nil, 0)
	fmt.Println(face.NumPalettes(), len(palette), palette[5])
	// Output:
	// 1 71 {0 191 165 255}
}

// A face that is only bitmaps has no outlines, and still shapes and has metrics.
func ExampleFace_BestBitmap() {
	face := loadEmoji("NotoColorEmoji-CBDT-subset.ttf")
	run, _ := onefont.Shape("\U0001F1FA\U0001F1F8", face)
	bm, _ := face.BestBitmap(run.Glyphs[0], 32)
	fmt.Println(face.HasOutlines(), run.Glyphs, bm.Format, bm.PpemX, bm.Width, bm.Height, bm.X, bm.Y)
	// Output:
	// false [22] png 109 136 128 0 -27
}

func ExampleFace_SVGDocument() {
	doc := []byte(`<svg><g id="glyph2"/></svg>`)
	face, _ := onefont.Parse(fonttest.With(fonttest.TrueType(),
		fonttest.Table{Tag: "SVG ", Data: fonttest.SVG(fonttest.SVGDoc{First: 1, Last: 3, Data: doc})}))
	d, ok := face.SVGDocument(2)
	fmt.Println(ok, d.First, d.Last, d.Compressed, string(d.Data))
	// Output:
	// true 1 3 false <svg><g id="glyph2"/></svg>
}

func ExampleWithMaxFileSize() {
	data := fonttest.TrueType()
	_, err := onefont.Parse(data, onefont.WithMaxFileSize(1<<10))
	fmt.Println(err)
	// Output:
	// onefont: limit exceeded: font data of 1044 bytes is longer than 1024
}

func ExampleFace_ColorFormats() {
	face := loadEmoji("NotoColorEmoji-COLRv1-subset.ttf")
	f := face.ColorFormats(face.GlyphIndex('\U0001F600'))
	fmt.Println(f&onefont.ColorPaint != 0, f&onefont.ColorBitmap != 0)
	// Output:
	// true false
}

// A face with morx and no GSUB (Apple's emoji fonts) forms ligatures with
// the AAT state machine: here A followed by B becomes glyph 9.
func ExampleShape_morx() {
	classes := fonttest.AATLookup6(map[int]int{1: 4, 2: 5}) // A is class 4, B is class 5
	components := make([]int, 12)
	components[1] = 1
	body := fonttest.MorxLigature(6, classes,
		[][]int{{0, 0, 0, 0, 1, 0}, {0, 0, 0, 0, 0, 2}},
		[][]int{{0, 0, 0}, {1, 0x8000, 0}, {0, 0xA000, 0}},
		[]uint32{0, 0xC0000000}, components, []int{0, 9})
	morx := fonttest.Morx(1, fonttest.MorxSubtable{Kind: 2, Body: body})
	face, _ := onefont.Parse(fonttest.With(fonttest.Cover("ABCDEFGHIJ"), fonttest.Table{Tag: "morx", Data: morx}))
	run, _ := onefont.Shape("xABC", face)
	fmt.Println(run.Glyphs, run.Clusters)
	// Output:
	// [0 9 3] [0 1 3]
}
