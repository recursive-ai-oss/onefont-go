// Package complexshape holds the shapers for the Universal Shaping Engine
// scripts, Khmer, Myanmar, Tibetan, and Thai and Lao. Each follows the
// matching Microsoft script development page; the notes on the types say
// which sections.
package complexshape

import (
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
	runes []rune
	src   []int32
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
// character before the group (or of the first passed mark when the vowel
// starts the text), so the whole group stays in the consonant's cluster and
// cluster values keep their order.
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
	own, follow := int32(0), false // follow: marks after a vowel take own
	for i, r := range t.Runes {
		if r != 0x0E33 && r != 0x0EB3 {
			x := t.Src[i]
			if follow && shaping.IsMark(r) {
				x = own
			} else {
				follow = false
			}
			out = append(out, r)
			src = append(src, x)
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
		own = t.Src[i]
		switch {
		case at > 0:
			own = src[at-1]
		case at < len(out):
			own = src[at]
		}
		follow = true
		out = append(out, 0)
		src = append(src, 0)
		copy(out[at+1:], out[at:])
		copy(src[at+1:], src[at:])
		out[at], src[at] = nik, own
		out = append(out, aa)
		src = append(src, own)
	}
	t.Runes, s.runes = out, t.Runes
	t.Src, s.src = src, t.Src
}
