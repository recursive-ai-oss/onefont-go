package complexshape

import (
	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
)

// scratch holds the rune buffers a Prepare step swaps with the text's.
type scratch struct {
	runes []rune
	src   []int32
	text  []rune // character of every glyph, for Setup
}

// swap makes out, src the text's content and keeps the old slices as scratch.
func (s *scratch) swap(t *shaping.Text, out []rune, src []int32) {
	t.Runes, s.runes = out, t.Runes
	t.Src, s.src = src, t.Src
}

// insertDottedCircles puts U+25CC in front of every syllable that needs one,
// when the face has the glyph. The circle takes the source index of the
// syllable's first character, so it shares its cluster.
func (s *scratch) insertDottedCircles(c *shaping.Context, t *shaping.Text, sylls []shapeprep.Syllable) {
	if !c.Covers(0x25CC) {
		return
	}
	n := 0
	for _, y := range sylls {
		if y.NeedsDottedCircle() {
			n++
		}
	}
	if n == 0 {
		return
	}
	out, src := s.runes[:0], s.src[:0]
	for _, y := range sylls {
		if y.NeedsDottedCircle() {
			out = append(out, 0x25CC)
			src = append(src, t.Src[y.Start])
		}
		out = append(out, t.Runes[y.Start:y.End]...)
		src = append(src, t.Src[y.Start:y.End]...)
	}
	s.swap(t, out, src)
}

// glyphText fills s.text with the characters of b's glyphs.
func (s *scratch) glyphText(b *otlayout.Buffer) []rune {
	s.text = s.text[:0]
	for _, cp := range b.Cp {
		s.text = append(s.text, rune(cp))
	}
	return s.text
}

// syllableNumber is the number a shaper gives the k-th syllable: 1 to 255,
// wrapping, so two neighbours never share one.
func syllableNumber(k int) uint8 { return uint8(k%255 + 1) }
