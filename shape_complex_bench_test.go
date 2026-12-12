package onefont

import (
	"strings"
	"testing"
)

// The complex-script benchmarks shape one paragraph per script into a reused
// Shaper and Run.

func BenchmarkShapeBalinese(b *testing.B) {
	f := dataFace(b, "NotoSansBalinese-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\u1b13\u1b35\u1b44\u1b13\u1b3e\u1b13\u1b3f\u1b04 \u1b13\u1b44\u1b2d\u1b36 ", 30), WithScript("Bali"))
}

func BenchmarkShapeJavanese(b *testing.B) {
	f := dataFace(b, "NotoSansJavanese-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\ua98f\ua9c0\ua98f\ua9ba\ua98f\ua982 \ua98f\ua9bf\ua9b6 ", 30), WithScript("Java"))
}

func BenchmarkShapeKhmer(b *testing.B) {
	f := dataFace(b, "NotoSansKhmer-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\u1780\u17d2\u179a\u17c1 \u1780\u17d2\u1781\u17b6\u17c6 \u179f\u17c4\u17d2\u178f ", 30), WithScript("Khmr"))
}

func BenchmarkShapeMyanmar(b *testing.B) {
	f := dataFace(b, "NotoSansMyanmar-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\u1000\u103c\u1031\u102c\u1004\u103a\u1039\u1000\u103b\u102d\u102f\u1036 \u1019\u103a ", 30), WithScript("Mymr"))
}

func BenchmarkShapeTibetan(b *testing.B) {
	f := dataFace(b, "NotoSerifTibetan-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\u0f56\u0f66\u0f92\u0fb2\u0f74\u0f66\u0f0b\u0f40\u0f72\u0f4f\u0f7c\u0f0b ", 30), WithScript("Tibt"))
}

func BenchmarkShapeThai(b *testing.B) {
	f := dataFace(b, "NotoSansThai-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\u0e01\u0e33\u0e01\u0e48\u0e33\u0e1b\u0e35 \u0e02\u0e49\u0e32\u0e27 ", 40), WithScript("Thai"))
}

func BenchmarkShapeLao(b *testing.B) {
	f := dataFace(b, "NotoSansLao-Subset-Regular.ttf")
	benchShape(b, f, strings.Repeat("\u0e81\u0eb3\u0e81\u0ec8\u0eb3\u0e99\u0eb4 \u0e84\u0eb3 ", 40), WithScript("Laoo"))
}
