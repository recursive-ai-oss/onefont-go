package segment

import "recursiveai.org/go/onefont/internal/ucd"

// Words appends to dst the word boundaries of text (UAX #29 section 4) as
// rune indices: 0, every boundary, and len(text). Empty text has none.
func (s *Segmenter) Words(dst []int, text []rune) []int {
	text = text[:min(len(text), MaxText)]
	n := len(text)
	if n == 0 {
		return dst
	}

	// WB4: Extend, Format and ZWJ characters attach to the character before
	// them, so the text is a sequence of units, each a head character with its
	// attached characters. A unit follows the head's Word_Break value. The
	// exception is after the start of text, CR, LF and Newline, where the
	// attached characters stand alone.
	s.start = growI32(s.start, n)[:0]
	s.typ = growU8(s.typ, n)[:0]
	for i, r := range text {
		c := uint8(ucd.WordBreakOf(r))
		if len(s.typ) > 0 && (c == ucd.WB_Extend || c == ucd.WB_Format || c == ucd.WB_ZWJ) {
			p := s.typ[len(s.typ)-1]
			if p != ucd.WB_CR && p != ucd.WB_LF && p != ucd.WB_Newline {
				continue
			}
		}
		s.start = append(s.start, int32(i))
		s.typ = append(s.typ, c)
	}
	t := s.typ
	nu := len(t)

	dst = append(dst, 0) // WB1
	ri := 0              // regional indicator units immediately before the boundary
	if t[0] == ucd.WB_Regional_Indicator {
		ri = 1
	}
	for u := 1; u < nu; u++ {
		p, c := t[u-1], t[u]
		var p2, nx, nx2 uint8 = ucd.WB_Other, ucd.WB_Other, ucd.WB_Other
		if u >= 2 {
			p2 = t[u-2]
		}
		if u+1 < nu {
			nx = t[u+1]
		}
		_ = nx2
		brk := wordBreakBetween(text, s.start, u, p2, p, c, nx, ri)
		if brk {
			dst = append(dst, int(s.start[u]))
		}
		if c == ucd.WB_Regional_Indicator {
			ri++
		} else {
			ri = 0
		}
	}
	return append(dst, n) // WB2
}

func isAHLetter(c uint8) bool { return c == ucd.WB_ALetter || c == ucd.WB_Hebrew_Letter }

func isMidNumLetQ(c uint8) bool { return c == ucd.WB_MidNumLet || c == ucd.WB_Single_Quote }

// wordBreakBetween decides the boundary before unit u, given the Word_Break
// types of the units around it: p2 and p before, c the unit itself, nx after.
// ri counts the regional indicator units just before the boundary.
func wordBreakBetween(text []rune, start []int32, u int, p2, p, c, nx uint8, ri int) bool {
	switch {
	case p == ucd.WB_CR && c == ucd.WB_LF: // WB3
		return false
	case p == ucd.WB_Newline || p == ucd.WB_CR || p == ucd.WB_LF: // WB3a
		return true
	case c == ucd.WB_Newline || c == ucd.WB_CR || c == ucd.WB_LF: // WB3b
		return true
	}
	// WB3c and WB3d look at the characters themselves, which may be
	// attached to a unit.
	first := text[start[u]]
	last := text[start[u]-1]
	if ucd.WordBreakOf(last) == ucd.WB_ZWJ && ucd.ExtendedPictographic(first) { // WB3c
		return false
	}
	if ucd.WordBreakOf(last) == ucd.WB_WSegSpace && c == ucd.WB_WSegSpace { // WB3d
		return false
	}
	// WB4: attached characters never start a boundary; units already
	// reflect it. Rules WB5 to WB16 run on the unit types.
	switch {
	case isAHLetter(p) && isAHLetter(c): // WB5
		return false
	case isAHLetter(p) && (c == ucd.WB_MidLetter || isMidNumLetQ(c)) && isAHLetter(nx): // WB6
		return false
	case isAHLetter(p2) && (p == ucd.WB_MidLetter || isMidNumLetQ(p)) && isAHLetter(c): // WB7
		return false
	case p == ucd.WB_Hebrew_Letter && c == ucd.WB_Single_Quote: // WB7a
		return false
	case p == ucd.WB_Hebrew_Letter && c == ucd.WB_Double_Quote && nx == ucd.WB_Hebrew_Letter: // WB7b
		return false
	case p2 == ucd.WB_Hebrew_Letter && p == ucd.WB_Double_Quote && c == ucd.WB_Hebrew_Letter: // WB7c
		return false
	case p == ucd.WB_Numeric && c == ucd.WB_Numeric: // WB8
		return false
	case isAHLetter(p) && c == ucd.WB_Numeric: // WB9
		return false
	case p == ucd.WB_Numeric && isAHLetter(c): // WB10
		return false
	case p2 == ucd.WB_Numeric && (p == ucd.WB_MidNum || isMidNumLetQ(p)) && c == ucd.WB_Numeric: // WB11
		return false
	case p == ucd.WB_Numeric && (c == ucd.WB_MidNum || isMidNumLetQ(c)) && nx == ucd.WB_Numeric: // WB12
		return false
	case p == ucd.WB_Katakana && c == ucd.WB_Katakana: // WB13
		return false
	case (isAHLetter(p) || p == ucd.WB_Numeric || p == ucd.WB_Katakana || p == ucd.WB_ExtendNumLet) && c == ucd.WB_ExtendNumLet: // WB13a
		return false
	case p == ucd.WB_ExtendNumLet && (isAHLetter(c) || c == ucd.WB_Numeric || c == ucd.WB_Katakana): // WB13b
		return false
	case p == ucd.WB_Regional_Indicator && c == ucd.WB_Regional_Indicator && ri%2 == 1: // WB15, WB16
		return false
	}
	return true // WB999
}
