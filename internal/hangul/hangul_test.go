package hangul

import (
	"slices"
	"testing"

	"recursiveai.org/go/onefont/internal/shaping"
)

// prepare runs Prepare over in with a face that covers exactly the given
// characters and returns the runes, source indices and roles.
func prepare(in []rune, covered map[rune]bool) ([]rune, []int32, []uint8) {
	s := &Shaper{}
	t := &shaping.Text{Runes: slices.Clone(in)}
	for i := range in {
		t.Src = append(t.Src, int32(i))
	}
	s.Prepare(&shaping.Context{Covers: func(r rune) bool { return covered[r] }}, t)
	return t.Runes, t.Src, s.role
}

func set(rs ...rune) map[rune]bool {
	m := map[rune]bool{}
	for _, r := range rs {
		m[r] = true
	}
	return m
}

func TestPrepare(t *testing.T) {
	const (
		ga, gag, gagg = 0xAC00, 0xAC01, 0xAC02 // ga, gak, gakk
		L, V, T       = 0x1100, 0x1161, 0x11A8 // kiyeok, a, kiyeok
		T2            = 0x11A9                 // ssangkiyeok
	)
	jamo := set(L, V, 0x1162, T, T2, 0x1113, 0x115F, 0x1160, 0x11C3, 0xD7B0, 0xD7CB)
	withSyl := func(rs ...rune) map[rune]bool {
		m := set(rs...)
		for r := range jamo {
			m[r] = true
		}
		return m
	}
	cases := []struct {
		name  string
		in    []rune
		cover map[rune]bool
		want  []rune
		src   []int32
		roles []uint8
	}{
		{"LV composes", []rune{L, V}, withSyl(ga), []rune{ga}, []int32{0}, []uint8{0}},
		{"LVT composes", []rune{L, V, T}, withSyl(ga, gag), []rune{gag}, []int32{0}, []uint8{0}},
		{"LV stays as jamo", []rune{L, V}, jamo, []rune{L, V}, []int32{0, 0}, []uint8{roleL, roleV}},
		{"LVT stays when only LV is there", []rune{L, V, T2}, withSyl(ga), []rune{L, V, T2}, []int32{0, 0, 0}, []uint8{roleL, roleV, roleT}},
		{"lone L, V and T take no role", []rune{L, 0x11C3}, jamo, []rune{L, 0x11C3}, []int32{0, 1}, []uint8{0, 0}},
		{"second vowel is not part of the syllable", []rune{L, V, V}, withSyl(ga), []rune{ga, V}, []int32{0, 2}, []uint8{0, 0}},
		{"second trailing consonant", []rune{L, V, T, T}, withSyl(ga, gag), []rune{gag, T}, []int32{0, 3}, []uint8{0, 0}},
		{"archaic leading consonant", []rune{0x1113, V}, withSyl(ga), []rune{0x1113, V}, []int32{0, 0}, []uint8{roleL, roleV}},
		{"filler vowel", []rune{L, 0x1160, T}, withSyl(ga), []rune{L, 0x1160, T}, []int32{0, 0, 0}, []uint8{roleL, roleV, roleT}},
		{"both fillers", []rune{0x115F, 0x1160}, jamo, []rune{0x115F, 0x1160}, []int32{0, 0}, []uint8{roleL, roleV}},
		{"extended jamo", []rune{L, 0xD7B0, 0xD7CB}, jamo, []rune{L, 0xD7B0, 0xD7CB}, []int32{0, 0, 0}, []uint8{roleL, roleV, roleT}},
		{"leading consonant before a syllable's leading consonant", []rune{L, L, V}, withSyl(ga), []rune{L, ga}, []int32{0, 1}, []uint8{0, 0}},
		{"precomposed kept", []rune{gagg}, withSyl(gagg), []rune{gagg}, []int32{0}, []uint8{0}},
		{"precomposed LVT taken apart", []rune{gagg}, jamo, []rune{L, V, T2}, []int32{0, 0, 0}, []uint8{roleL, roleV, roleT}},
		{"precomposed LV taken apart", []rune{ga}, jamo, []rune{L, V}, []int32{0, 0}, []uint8{roleL, roleV}},
		{"precomposed with nothing to take apart into", []rune{gagg}, set(), []rune{gagg}, []int32{0}, []uint8{0}},
		{"LV plus T composes to LVT", []rune{ga, T}, withSyl(ga, gag), []rune{gag}, []int32{0}, []uint8{0}},
		{"LV plus T without LVT takes the T in", []rune{ga, T2}, withSyl(ga), []rune{L, V, T2}, []int32{0, 0, 0}, []uint8{roleL, roleV, roleT}},
		{"missing LV plus T keeps the T apart", []rune{0xAC1C, T2}, jamo, []rune{L, 0x1162, T2}, []int32{0, 0, 1}, []uint8{roleL, roleV, 0}},
		{"LVT plus T keeps the T apart", []rune{gag, T}, withSyl(gag), []rune{gag, T}, []int32{0, 1}, []uint8{0, 0}},
		{"other text passes through", []rune{'a', L, V, ' '}, withSyl(ga), []rune{'a', ga, ' '}, []int32{0, 1, 3}, []uint8{0, 0, 0}},
	}
	for _, c := range cases {
		got, src, roles := prepare(c.in, c.cover)
		if !slices.Equal(got, c.want) || !slices.Equal(src, c.src) || !slices.Equal(roles, c.roles) {
			t.Errorf("%s:\n got  %U %v %v\n want %U %v %v", c.name, got, src, roles, c.want, c.src, c.roles)
		}
	}
}
