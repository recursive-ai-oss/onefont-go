package segment

import "recursiveai.org/go/onefont/internal/ucd"

// Sentences appends to dst the sentence boundaries of text (UAX #29 section
// 5) as rune indices: 0, every boundary, and len(text). Empty text has none.
func (s *Segmenter) Sentences(dst []int, text []rune) []int {
	text = text[:min(len(text), MaxText)]
	n := len(text)
	if n == 0 {
		return dst
	}

	// SB5: Extend and Format characters attach to the character before them,
	// except after the start of text or a paragraph separator. Units are a
	// head character with what attaches to it, typed by the head.
	s.start = growI32(s.start, n)[:0]
	s.typ = growU8(s.typ, n)[:0]
	for i, r := range text {
		c := uint8(ucd.SentenceBreakOf(r))
		if len(s.typ) > 0 && (c == ucd.SB_Extend || c == ucd.SB_Format) {
			p := s.typ[len(s.typ)-1]
			if p != ucd.SB_Sep && p != ucd.SB_CR && p != ucd.SB_LF {
				continue
			}
		}
		s.start = append(s.start, int32(i))
		s.typ = append(s.typ, c)
	}
	t := s.typ
	nu := len(t)

	dst = append(dst, 0) // SB1

	// phase tracks the text before the boundary against SATerm Close* Sp*:
	// 0 none, 1 after SATerm Close*, 2 after SATerm Close* Sp+.
	phase := 0
	aterm := false // the terminator that began the phase is an ATerm
	if isSATerm(t[0]) {
		phase, aterm = 1, t[0] == ucd.SB_ATerm
	}
	// lower caches the SB8 lookahead for the current terminator (0 unknown,
	// 1 yes, 2 no). The units between the terminator and the boundary are
	// Close and Sp, which the lookahead skips, so the answer holds for every
	// boundary of the phase. The lookahead stops at the next SATerm, so the
	// scans of different terminators do not overlap.
	lower := 0
	for u := 1; u < nu; u++ {
		p, c := t[u-1], t[u]
		brk := true
		switch {
		case p == ucd.SB_CR && c == ucd.SB_LF: // SB3
			brk = false
		case p == ucd.SB_Sep || p == ucd.SB_CR || p == ucd.SB_LF: // SB4
		case p == ucd.SB_ATerm && c == ucd.SB_Numeric: // SB6
			brk = false
		case p == ucd.SB_ATerm && u >= 2 && (t[u-2] == ucd.SB_Upper || t[u-2] == ucd.SB_Lower) && c == ucd.SB_Upper: // SB7
			brk = false
		case phase > 0 && aterm && lowerAhead(t, u, &lower): // SB8
			brk = false
		case phase > 0 && (c == ucd.SB_SContinue || isSATerm(c)): // SB8a
			brk = false
		case phase == 1 && (c == ucd.SB_Close || c == ucd.SB_Sp || isParaSep(c)): // SB9
			brk = false
		case phase > 0 && (c == ucd.SB_Sp || isParaSep(c)): // SB10
			brk = false
		case phase > 0: // SB11
		default: // SB998
			brk = false
		}
		if brk {
			dst = append(dst, int(s.start[u]))
		}
		switch {
		case isSATerm(c):
			phase, aterm, lower = 1, c == ucd.SB_ATerm, 0
		case phase == 1 && c == ucd.SB_Close:
		case phase > 0 && c == ucd.SB_Sp:
			phase = 2
		default:
			phase = 0
		}
	}
	return append(dst, n) // SB2
}

func lowerAhead(t []uint8, u int, cache *int) bool {
	if *cache == 0 {
		*cache = 2
		if followedByLower(t, u) {
			*cache = 1
		}
	}
	return *cache == 1
}

func isSATerm(c uint8) bool { return c == ucd.SB_STerm || c == ucd.SB_ATerm }

func isParaSep(c uint8) bool { return c == ucd.SB_Sep || c == ucd.SB_CR || c == ucd.SB_LF }

// followedByLower reports whether the units from u on match
// (not (OLetter | Upper | Lower | ParaSep | SATerm))* Lower (rule SB8).
func followedByLower(t []uint8, u int) bool {
	for ; u < len(t); u++ {
		switch c := t[u]; {
		case c == ucd.SB_Lower:
			return true
		case c == ucd.SB_OLetter || c == ucd.SB_Upper || isParaSep(c) || isSATerm(c):
			return false
		}
	}
	return false
}
