package onefont_test

import (
	"errors"
	"fmt"

	"recursiveai.org/go/onefont"
	"recursiveai.org/go/onefont/internal/fonttest"
)

func ExampleParse() {
	face, err := onefont.Parse(fonttest.TrueType())
	if err != nil {
		panic(err)
	}
	m := face.Metrics()
	fmt.Println(face.FullName(), face.UnitsPerEm(), face.NumGlyphs(), face.OutlineFormat())
	fmt.Println(m.Ascender, m.Descender, m.LineGap)
	// Output:
	// Test Family Regular 1000 7 truetype
	// 800 -200 90
}

func ExampleParse_errors() {
	_, err := onefont.Parse([]byte("not a font, but long enough to have a header"))
	fmt.Println(err)
	fmt.Println(errors.Is(err, onefont.ErrInvalidFont))
	// Output:
	// onefont: invalid font: sfnt: unknown sfnt version
	// true
}

func ExampleWithFace() {
	ttc := fonttest.Collection(fonttest.TrueType(), fonttest.CFF())
	n, _ := onefont.NumFaces(ttc)
	for i := range n {
		face, err := onefont.Parse(ttc, onefont.WithFace(i))
		if err != nil {
			panic(err)
		}
		fmt.Println(i, face.OutlineFormat())
	}
	_, err := onefont.Parse(ttc, onefont.WithFace(n))
	fmt.Println(err)
	// Output:
	// 0 truetype
	// 1 cff
	// onefont: face index out of range: ttc: collection has fewer faces
}

func ExampleFace_GlyphIndex() {
	face, _ := onefont.Parse(fonttest.TrueType())
	fmt.Println(face.GlyphIndex('A'), face.GlyphIndex('B'), face.GlyphIndex('z'))
	// Output: 1 2 0
}

func ExampleFace_HMetrics() {
	face, _ := onefont.Parse(fonttest.TrueType())
	adv, lsb := face.HMetrics(1)
	fmt.Println(adv, lsb)
	// Output: 600 10
}

func ExampleFace_Kern() {
	face, _ := onefont.Parse(fonttest.TrueType())
	fmt.Println(face.Kern(1, 2), face.Kern(2, 1))
	// Output: -30 0
}

func ExampleFace_Name() {
	face, _ := onefont.Parse(fonttest.TrueType())
	fmt.Println(face.Name(onefont.NameFamily), "|", face.Family(), "|", face.PostScriptName())
	// Output: Test Family | Test Typographic | TestFamily-Regular
}

func ExampleFace_NameRecords() {
	face, _ := onefont.Parse(fonttest.TrueType())
	for r := range face.NameRecords() {
		if r.Platform == onefont.PlatformMacintosh {
			fmt.Println(r.ID, r.Value)
		}
	}
	// Output:
	// 1 Mac Family
	// 4 Café
}

func ExampleFace_Table() {
	face, _ := onefont.Parse(fonttest.TrueType())
	fmt.Println(face.HasTable(onefont.TagGSUB), len(face.Table(onefont.TagHead)))
	fmt.Println(face.Tags()[0], onefont.MakeTag("kern") == onefont.TagKern)
	// Output:
	// false 54
	// OS/2 true
}

func ExampleFace_GlyphPath() {
	face, _ := onefont.Parse(fonttest.TrueType())
	path, _ := face.GlyphPath(face.GlyphIndex('B'))
	for s := range path.All() {
		fmt.Println(s.Kind, s.Pts)
	}
	// Output:
	// move [{0 0} {0 0} {0 0}]
	// quad [{250 500} {500 0} {0 0}]
	// close [{0 0} {0 0} {0 0}]
}

type printer struct{}

func (printer) MoveTo(x, y float32)         { fmt.Println("M", x, y) }
func (printer) LineTo(x, y float32)         { fmt.Println("L", x, y) }
func (printer) QuadTo(cx, cy, x, y float32) { fmt.Println("Q", cx, cy, x, y) }
func (printer) CubicTo(a, b, c, d, x, y float32) {
	fmt.Println("C", a, b, c, d, x, y)
}
func (printer) Close() { fmt.Println("Z") }

func ExampleFace_Outline() {
	face, _ := onefont.Parse(fonttest.CFF())
	if err := face.Outline(face.GlyphIndex('B'), printer{}); err != nil {
		panic(err)
	}
	// Output:
	// M 0 0
	// C 100 200 200 200 300 0
	// L 0 0
	// Z
}

func ExampleFace_GlyphIndexVariation() {
	face, _ := onefont.Parse(fonttest.TrueType())
	_, ok := face.GlyphIndexVariation('A', 0xFE00)
	fmt.Println(ok)
	// Output: false
}
