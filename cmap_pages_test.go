package onefont

import (
	"sync"
	"testing"
)

// TestGlyphIndexPagesMatchTable compares GlyphIndex, cold and warm, with a
// direct read of the subtable for every code point of the first planes.
func TestGlyphIndexPagesMatchTable(t *testing.T) {
	for _, name := range []string{"NotoSans-Shaping-Subset.ttf", "NotoSansCJK-Subset.otf", "NotoSansArabic-Subset-Regular.ttf"} {
		f := dataFace(t, name)
		for r := rune(-3); r < 0x30000; r++ {
			if got, want := f.GlyphIndex(r), f.glyphIndexSlow(r); got != want {
				t.Fatalf("%s: GlyphIndex(%U) = %d, table says %d", name, r, got, want)
			}
		}
	}
}

// TestGlyphIndexConcurrent fills the page cache from many goroutines; run with
// -race.
func TestGlyphIndexConcurrent(t *testing.T) {
	f := dataFace(t, "NotoSans-Shaping-Subset.ttf")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := rune(0); r < 0x3000; r++ {
				if f.GlyphIndex(r) != f.glyphIndexSlow(r) {
					t.Errorf("GlyphIndex(%U) differs from the table", r)
					return
				}
			}
		}()
	}
	wg.Wait()
}
