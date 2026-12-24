// Package complexshape holds the shapers for the Universal Shaping Engine
// scripts, Khmer, Myanmar, Tibetan, and Thai and Lao. Each follows the
// matching Microsoft script development page; the notes on the types say
// which sections.
package complexshape

import (
	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shaping"
)

// ThaiLao shapes Thai and Lao. Both use the default feature set. The one
// script-specific step is SARA AM (U+0E33, U+0EB3), which the Thai and Lao
// pages ask for to be split into NIKHAHIT (U+0E4D, U+0ECD) and SARA AA
// (U+0E32, U+0EB2) with the ring placed on the consonant. The ring goes in
// front of the above-base vowels and tone marks written before the vowel, so
// the font's mark positioning stacks those above it.
type ThaiLao struct {
	shaping.Default
	runes  []rune
	src    []int32
	walked int // cluster values read after the vowels, for tests
}

// NewThaiLao returns the Thai and Lao shaper.
func NewThaiLao() shaping.Shaper { return &ThaiLao{} }

// Prepare splits SARA AM, then normalises as the default shaper does.
func (s *ThaiLao) Prepare(c *shaping.Context, t *shaping.Text) {
	s.splitAm(t)
	s.Default.Prepare(c, t)
}

// isThaiLaoAbove reports whether r is a Thai or Lao mark that sits above the
// base: the above vowels, the tone marks and the other upper signs.
func isThaiLaoAbove(r rune) bool {
	switch {
	case r == 0x0E31, r >= 0x0E34 && r <= 0x0E37, r >= 0x0E47 && r <= 0x0E4E:
		return true
	case r == 0x0EB1, r >= 0x0EB4 && r <= 0x0EB7, r == 0x0EBB, r >= 0x0EC8 && r <= 0x0ECD:
		return true
	}
	return false
}

// splitAm replaces each SARA AM by its two parts and moves the first part in
// front of the above marks just before it. The parts, the marks the ring
// passes and the marks typed after the vowel all take the cluster of the
// character before the group, which Setup arranges. Both parts keep the
// source index of the vowel, so they report it as their origin.
func (s *ThaiLao) splitAm(t *shaping.Text) {
	has := false
	for _, r := range t.Runes {
		if r == 0x0E33 || r == 0x0EB3 {
			has = true
			break
		}
	}
	if !has {
		return
	}
	out, src := s.runes[:0], s.src[:0]
	for i, r := range t.Runes {
		if r != 0x0E33 && r != 0x0EB3 {
			out = append(out, r)
			src = append(src, t.Src[i])
			continue
		}
		nik, aa := rune(0x0E4D), rune(0x0E32)
		if r == 0x0EB3 {
			nik, aa = 0x0ECD, 0x0EB2
		}
		at := len(out)
		for at > 0 && isThaiLaoAbove(out[at-1]) {
			at--
		}
		out = append(out, 0)
		src = append(src, 0)
		copy(out[at+1:], out[at:])
		copy(src[at+1:], src[at:])
		out[at], src[at] = nik, t.Src[i]
		out = append(out, aa)
		src = append(src, t.Src[i])
	}
	t.Runes, s.runes = out, t.Runes
	t.Src, s.src = src, t.Src
}

// Setup puts the parts of each split SARA AM, the marks the ring passed and
// the marks typed after the vowel in the cluster of the character before the
// group (of the first passed mark when the vowel starts the text), so the
// whole group stays in the consonant's cluster and cluster values keep their
// order.
func (s *ThaiLao) Setup(c *shaping.Context, plan *otlayout.Plan, b *otlayout.Buffer) {
	for j := 1; j < len(b.ID); j++ {
		if cp := b.Cp[j]; cp != 0x0E32 && cp != 0x0EB2 {
			continue
		}
		i := j - 1
		for i >= 0 && b.Src[i] != b.Src[j] {
			if cp := b.Cp[i]; !isThaiLaoAbove(rune(cp)) {
				i = -1
				break
			}
			i--
		}
		if i < 0 || (b.Cp[i] != 0x0E4D && b.Cp[i] != 0x0ECD) {
			continue
		}
		home := b.Cluster[j]
		switch {
		case i > 0:
			home = b.Cluster[i-1]
		case i+1 < j:
			home = b.Cluster[i+1]
		}
		old := b.Cluster[j]
		// Text that is one grapheme cluster already has the group at home, and
		// walking the cluster at every vowel would be quadratic.
		if home == old && b.Cluster[i] == home {
			for k := i + 1; k < j; k++ {
				b.Cluster[k] = home
			}
			continue
		}
		for k := i; k <= j; k++ {
			b.Cluster[k] = home
		}
		for k := j + 1; k < len(b.ID) && b.Cluster[k] == old; k++ {
			b.Cluster[k] = home
			s.walked++
		}
	}
}

// Walked returns how many cluster values Setup has rewritten after vowels.
func (s *ThaiLao) Walked() int { return s.walked }
