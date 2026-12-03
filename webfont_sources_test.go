package onefont

import (
	"os"
	"path/filepath"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// TestWriteWebFontSources writes the fonts testdata/webfont is made from when
// WEBFONT_SOURCES names a directory; make.py there turns them into WOFF and
// WOFF2 files.
func TestWriteWebFontSources(t *testing.T) {
	dir := os.Getenv("WEBFONT_SOURCES")
	if dir == "" {
		t.Skip("WEBFONT_SOURCES not set")
	}
	files := map[string][]byte{
		"truetype.ttf":   fonttest.TrueType(),
		"cff.otf":        fonttest.CFF(),
		"cff2.otf":       fonttest.CFF2(),
		"collection.ttc": fonttest.Collection(fonttest.TrueType(), fonttest.TrueType()),
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
