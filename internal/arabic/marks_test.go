package arabic

import (
	"slices"
	"testing"

	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
)

func TestReorderMarks(t *testing.T) {
	const (
		fatha, damma, kasra, shadda, sukun = 0x064E, 0x064F, 0x0650, 0x0651, 0x0652
		hamzaAbove, hamzaBelow, maddah     = 0x0654, 0x0655, 0x0653
		supAlef                            = 0x0670
	)
	for _, tc := range []struct {
		name     string
		in, want []rune
	}{
		// Canonical order puts the damma (31) before the shadda (33); the
		// shadda stacks closer to the base.
		{"shadda first", []rune{damma, shadda}, []rune{shadda, damma}},
		{"shadda with vowel and sukun", []rune{fatha, shadda, sukun}, []rune{shadda, fatha, sukun}},
		// Hamza above (class 230, MCM) comes after damma canonically but sits
		// closer to the base.
		{"hamza above under damma", []rune{damma, hamzaAbove}, []rune{hamzaAbove, damma}},
		{"hamza below under kasra", []rune{kasra, hamzaBelow}, []rune{hamzaBelow, kasra}},
		// MCM below go before MCM above, which go before shadda.
		{"all three", []rune{kasra, shadda, hamzaAbove, hamzaBelow}, []rune{hamzaBelow, hamzaAbove, shadda, kasra}},
		// Maddah is not an MCM; a sequence of class 230 that does not begin
		// with an MCM is left alone.
		{"maddah then hamza", []rune{maddah, hamzaAbove}, []rune{maddah, hamzaAbove}},
		{"superscript alef", []rune{supAlef, maddah}, []rune{supAlef, maddah}},
		{"single", []rune{fatha}, []rune{fatha}},
	} {
		// Canonical order is what the normaliser leaves; sort by class first.
		run := slices.Clone(tc.in)
		src := make([]int32, len(run))
		for i := range src {
			src[i] = int32(i)
		}
		tx := &shaping.Text{Runes: append([]rune{'x'}, run...), Src: append([]int32{0}, src...)}
		canonical(tx)
		reorderMarks(tx)
		want := append([]rune{'x'}, tc.want...)
		if !slices.Equal(tx.Runes, want) {
			t.Errorf("%s: got %U, want %U", tc.name, tx.Runes, want)
		}
	}
}

// canonical sorts the marks after the base by class, as the normaliser does
// before reorderMarks sees them.
func canonical(t *shaping.Text) {
	type pair struct {
		r   rune
		src int32
	}
	ps := make([]pair, 0, len(t.Runes)-1)
	for i := 1; i < len(t.Runes); i++ {
		ps = append(ps, pair{t.Runes[i], t.Src[i]})
	}
	slices.SortStableFunc(ps, func(a, b pair) int { return int(shapeprep.CombiningClass(a.r)) - int(shapeprep.CombiningClass(b.r)) })
	for i, p := range ps {
		t.Runes[i+1], t.Src[i+1] = p.r, p.src
	}
}

func TestReorderKeepsSourceIndices(t *testing.T) {
	tx := &shaping.Text{Runes: []rune{'x', 0x064F, 0x0651}, Src: []int32{0, 1, 2}}
	reorderMarks(tx)
	if !slices.Equal(tx.Runes, []rune{'x', 0x0651, 0x064F}) || !slices.Equal(tx.Src, []int32{0, 2, 1}) {
		t.Errorf("got %U %v", tx.Runes, tx.Src)
	}
}
