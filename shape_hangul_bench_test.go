package onefont

import (
	"strings"
	"testing"
)

// One paragraph each of Hangul (precomposed syllables, jamo that compose,
// archaic jamo that stay as jamo), Syriac (joining forms and the stretched
// abbreviation mark) and N'Ko, shaped into a reused Shaper and Run.

func BenchmarkShapeHangul(b *testing.B) {
	f := dataFace(b, "NotoSansCJKkr-Subset-Hangul.otf")
	benchShape(b, f, strings.Repeat("\ud55c\uad6d\uc5b4 \u1112\u1161\u11ab\u1100\u1173\u11af \u1100\u1161\u11a9 \u1113\u1161 \uac02 ", 30), WithScript("Hang"))
}

func BenchmarkShapeSyriac(b *testing.B) {
	f := dataFace(b, "NotoSansSyriac-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\u0715\u0710\u0712\u0710\u071f\u0710 \u070f\u0712\u0712\u0712\u0712 \u0720\u0710\u0721 ", 30), WithScript("Syrc"), WithDirection(DirectionRTL))
}

func BenchmarkShapeNKo(b *testing.B) {
	f := dataFace(b, "NotoSansNKo-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\u07ca\u07eb\u07cb\u07ec \u07ca\u07cb\u07cc\u07cd ", 40), WithScript("Nkoo"), WithDirection(DirectionRTL))
}
