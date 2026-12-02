package arabic

import (
	"slices"

	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
)

// isMCM reports whether r is a Modifier_Combining_Mark, the marks UAX #53
// keeps closest to the base (PropList.txt, Unicode 17.0.0,
// sha256 130dcddcaadaf071008bdfce1e7743e04fdfbc910886f017d9f9ac931d8c64dd).
func isMCM(r rune) bool {
	switch {
	case r >= 0x0654 && r <= 0x0655, r == 0x0658, r == 0x06DC, r == 0x06E3,
		r >= 0x06E7 && r <= 0x06E8, r >= 0x08CA && r <= 0x08CB, r >= 0x08CD && r <= 0x08CF,
		r == 0x08D3, r == 0x08F3:
		return true
	}
	return false
}

// reorderMarks applies the Arabic Mark Transient Reordering Algorithm (UAX
// #53, section 3.2) to every run of non-starters in t. The text has already
// been normalised (canonical order), which is step 1; the steps that remain
// move shadda, then the leading MCM of the 230 class, then the leading MCM
// of the 220 class, to the front of the run.
func reorderMarks(t *shaping.Text) {
	r := t.Runes
	for i := 0; i < len(r); {
		if shapeprep.CombiningClass(r[i]) == 0 {
			i++
			continue
		}
		j := i + 1
		for j < len(r) && shapeprep.CombiningClass(r[j]) != 0 {
			j++
		}
		if j-i > 1 {
			reorderRun(r[i:j], t.Src[i:j])
		}
		i = j
	}
}

type mark struct {
	r   rune
	src int32
}

func reorderRun(r []rune, src []int32) {
	var small [16]mark
	ms := small[:0]
	for i := range r {
		ms = append(ms, mark{r[i], src[i]})
	}
	cc := func(m mark) uint8 { return shapeprep.CombiningClass(m.r) }
	// 2.1: shadda (class 33) moves to the beginning, keeping their order.
	// Moving is a stable partition.
	slices.SortStableFunc(ms, func(a, b mark) int {
		x, y := 0, 0
		if cc(a) != 33 {
			x = 1
		}
		if cc(b) != 33 {
			y = 1
		}
		return x - y
	})
	n33 := 0
	for _, m := range ms {
		if cc(m) == 33 {
			n33++
		}
	}
	rest := ms[n33:]
	// 2.2 and 2.3: within the sequence of class 230 (220) characters, the
	// MCM that lead the sequence move to the beginning of the run, 220 ones
	// before 230 ones. A sequence is a maximal stretch of one class in the
	// canonically ordered run, so it is the first such stretch.
	lead := func(class uint8) []mark {
		var out []mark
		for k := 0; k < len(rest); k++ {
			if cc(rest[k]) != class {
				continue
			}
			// The sequence of this class starts at k; take its leading MCM.
			e := k
			for e < len(rest) && cc(rest[e]) == class && isMCM(rest[e].r) {
				e++
			}
			out = append(out, rest[k:e]...)
			rest = slices.Delete(rest, k, e)
			return out
		}
		return nil
	}
	mcm230 := lead(230)
	mcm220 := lead(220)
	k := 0
	put := func(ms []mark) {
		for _, m := range ms {
			r[k], src[k] = m.r, m.src
			k++
		}
	}
	put(mcm220)
	put(mcm230)
	put(ms[:n33])
	put(rest)
}
