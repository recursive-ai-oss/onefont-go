package bench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"recursiveai.org/go/onefont"
)

// Fonts are subsets of Noto fonts (SIL OFL 1.1), see testdata/README.md.
const (
	fontLatin   = "NotoSans-Shaping-Subset.ttf"
	fontBidi    = "NotoSans-Bidi-Subset.ttf"
	fontArabic  = "NotoSansArabic-Subset-Regular.ttf"
	fontDeva    = "NotoSansDevanagari-Subset-Regular.ttf"
	fontThai    = "NotoSansThai-Subset-Regular.ttf"
	fontCJK     = "NotoSansCJK-Subset.otf"
	fontLatinTT = fontLatin
)

func readFont(tb testing.TB, name string) []byte {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		tb.Fatal(err)
	}
	return data
}

// seg is one run of a text that is already split by script and direction, so
// both libraries shape exactly the same pieces.
type seg struct {
	text   string
	script string // ISO 15924
	lang   string // BCP 47, may be empty
	rtl    bool
}

type shapeRow struct {
	name string
	font string
	segs []seg
}

func rep(s string, n int) string { return strings.Repeat(s, n) }

var shapeRows = []shapeRow{
	{"Latin", fontLatin, []seg{{rep("Efficient office workflow: AV To Wa fi fl ffi, the quick brown fox jumps over the lazy dog. ", 8), "Latn", "en", false}}},
	{"Arabic", fontArabic, []seg{{rep("\u0628\u0650\u0633\u0652\u0645\u0650 \u0627\u0644\u0644\u0651\u064e\u0647\u0650 \u0627\u0644\u0631\u0651\u064e\u062d\u0652\u0645\u064e\u0646\u0650 ", 20), "Arab", "ar", true}}},
	{"Devanagari", fontDeva, []seg{{rep("\u0928\u092e\u0938\u094d\u0924\u0947 \u0939\u093f\u0928\u094d\u0926\u0940 \u0915\u094d\u0937\u0924\u094d\u0930\u093f\u092f \u0915\u093f\u0924\u093e\u092c \u0936\u094d\u0930\u0940 ", 20), "Deva", "hi", false}}},
	{"Thai", fontThai, []seg{{rep("\u0e01\u0e33\u0e01\u0e48\u0e33\u0e1b\u0e35 \u0e02\u0e49\u0e32\u0e27 ", 40), "Thai", "th", false}}},
	{"CJK", fontCJK, []seg{{rep("\u3042\u3044\u3046\u3048\u304a\u304b\u304d\u304f\u3051\u3053\u65e5\u672c\u8a9e\u4e00\u4e8c\u4e09\u306e\u3067\u3059", 20), "Hani", "ja", false}}},
	{"Mixed", fontBidi, mixedSegs()},
}

func mixedSegs() []seg {
	var s []seg
	for range 14 {
		s = append(s,
			seg{"Hello ", "Latn", "en", false},
			seg{"\u05e9\u05dc\u05d5\u05dd", "Hebr", "he", true},
			seg{" world ", "Latn", "en", false},
			seg{"\u0645\u0631\u062d\u0628\u0627", "Arab", "ar", true},
			seg{" 123 end. ", "Latn", "en", false},
		)
	}
	return s
}

func (r shapeRow) bytes() int {
	n := 0
	for _, s := range r.segs {
		n += len(s.text)
	}
	return n
}

func dirOf(rtl bool) onefont.Direction {
	if rtl {
		return onefont.DirectionRTL
	}
	return onefont.DirectionLTR
}

// Texts for bidi and segmentation. Both sides read the same string.
var (
	textEnglish = rep("The quick brown fox jumps over the lazy dog. It's 3.5 times faster than (most) others! ", 12)
	textMixed   = rep("Hello \u05e9\u05dc\u05d5\u05dd world \u0645\u0631\u062d\u0628\u0627 123 (\u05d0\u05d1) end. ", 14)
	textCJK     = rep("\u65e5\u672c\u8a9e\u306e\u30c6\u30ad\u30b9\u30c8\u3001\u6587\u7ae0\u3067\u3059\u3002", 60)
	textEmoji   = rep("ab\u0301c \U0001f468\u200d\U0001f469\u200d\U0001f467 \U0001f1fa\U0001f1f8 \u0915\u093f \ud55c\u1100\u1161 ", 40)
)
