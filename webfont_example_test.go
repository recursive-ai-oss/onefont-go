package onefont_test

import (
	"fmt"
	"os"
	"path/filepath"

	"recursiveai.org/go/onefont"
)

// A web font is unpacked to a plain font before it is parsed. The limit
// stops a small file from asking for a very large amount of memory.
func ExampleUnwrapWebFont() {
	data, err := os.ReadFile(filepath.Join("testdata", "webfont", "NotoSans-Subset-Regular.woff2"))
	if err != nil {
		fmt.Println(err)
		return
	}
	if onefont.IsWebFont(data) {
		data, err = onefont.UnwrapWebFont(data, onefont.WithMaxFontSize(8<<20))
		if err != nil {
			fmt.Println(err)
			return
		}
	}
	face, err := onefont.Parse(data)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(face.Family(), face.NumGlyphs(), face.GlyphIndex('A') != 0)
	// Output: Noto Sans 520 true
}
