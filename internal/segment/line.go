package segment

import "recursiveai.org/go/onefont/internal/ucd"

// Break is one line break opportunity: the boundary just before rune Pos
// (or the end of the text), and whether the line must end there.
type Break struct {
	Pos       int
	Mandatory bool
}

// Per-unit flags, taken from the unit's first character.
const (
	fEA      = 1 << iota // East_Asian_Width is F, W or H
	fPi                  // General_Category Pi
	fPf                  // General_Category Pf
	fDotted              // U+25CC DOTTED CIRCLE
	fCnPict              // unassigned and Extended_Pictographic
	fEndsZWJ             // the unit's last character is a zero width joiner
)

const none = 0xFF // a class that matches no rule

// resolveLB applies rule LB1 to a Line_Break value: the classes that depend
// on context outside the algorithm resolve to the defaults the annex gives.
func resolveLB(r rune, c ucd.LineBreak) uint8 {
	switch c {
	case ucd.LB_AI, ucd.LB_SG, ucd.LB_XX:
		return ucd.LB_AL
	case ucd.LB_SA:
		if gc := ucd.GeneralCategoryOf(r); gc == ucd.GC_Mn || gc == ucd.GC_Mc {
			return ucd.LB_CM
		}
		return ucd.LB_AL
	case ucd.LB_CJ:
		return ucd.LB_NS
	}
	return uint8(c)
}

// Lines appends to dst the line break opportunities of text (UAX #14, rules
// LB2 to LB31, no tailoring). Positions are rune indices. The position 0
// never appears (LB2) and len(text) always does (LB3); it is mandatory when
// the text ends with a hard line break. Empty text has none.
func (s *Segmenter) Lines(dst []Break, text []rune) []Break {
	text = text[:min(len(text), MaxText)]
	n := len(text)
	if n == 0 {
		return dst
	}
	if s.Dictionary {
		base := len(dst)
		dst = s.lines(dst, text)
		return s.addDictionaryBreaks(dst, base, text)
	}
	return s.lines(dst, text)
}

// lines is Lines without the dictionary pass.
func (s *Segmenter) lines(dst []Break, text []rune) []Break {
	n := len(text)

	// LB9 and LB10: a combining mark or ZWJ attaches to the character before
	// it, unless that is a hard break, space or ZW, in which case it stands
	// alone as an alphabetic. Units are a head with what attaches to it.
	s.start = growI32(s.start, n)[:0]
	s.typ = growU8(s.typ, n)[:0]
	s.flag = growU8(s.flag, n)[:0]
	for i, r := range text {
		var c, f uint8
		if r < 0x80 {
			p := asciiProps[r]
			c, f = p[0], p[1]
		} else {
			c, f = unitProps(r)
		}
		s.addUnit(i, r, c, f)
	}
	return s.breaks(dst, n)
}

// LinesASCII is Lines for a text of ASCII characters only, given as a
// string: positions are byte offsets, which are rune indices here. It gives
// the breaks Lines gives for the same characters, without decoding.
func (s *Segmenter) LinesASCII(dst []Break, text string) []Break {
	n := len(text)
	if n == 0 {
		return dst
	}
	s.start = growI32(s.start, n)[:0]
	s.typ = growU8(s.typ, n)[:0]
	s.flag = growU8(s.flag, n)[:0]
	for i := 0; i < n; i++ {
		b := text[i]
		p := asciiProps[b&0x7F]
		s.addUnit(i, rune(b), p[0], p[1])
	}
	return s.breaks(dst, n)
}

// unitProps returns the line break class of r after rule LB1 and the unit
// flags that come from r when it heads a unit.
func unitProps(r rune) (c, f uint8) {
	c = resolveLB(r, ucd.LineBreakOf(r))
	switch ucd.EastAsianWidthOf(r) {
	case ucd.EA_F, ucd.EA_W, ucd.EA_H:
		f |= fEA
	}
	switch c {
	case ucd.LB_QU:
		switch ucd.GeneralCategoryOf(r) {
		case ucd.GC_Pi:
			f |= fPi
		case ucd.GC_Pf:
			f |= fPf
		}
	case ucd.LB_AL:
		if r == 0x25CC {
			f |= fDotted
		}
	}
	if ucd.ExtendedPictographic(r) && ucd.GeneralCategoryOf(r) == ucd.GC_Cn {
		f |= fCnPict // LB30b
	}
	return c, f
}

// asciiProps is unitProps for every ASCII character: most text is, and the
// property tables cost more than the rules that follow.
var asciiProps = func() (t [128][2]uint8) {
	for r := range rune(128) {
		t[r][0], t[r][1] = unitProps(r)
	}
	return
}()

// addUnit folds character r, number i of the text, with class c and flags f
// into the units: it attaches to the unit before it or starts one.
func (s *Segmenter) addUnit(i int, r rune, c, f uint8) {
	if c == ucd.LB_CM || c == ucd.LB_ZWJ {
		if k := len(s.typ); k > 0 {
			switch s.typ[k-1] {
			case ucd.LB_BK, ucd.LB_CR, ucd.LB_LF, ucd.LB_NL, ucd.LB_SP, ucd.LB_ZW:
			default:
				// LB8a looks at whether the character before a boundary is
				// a ZWJ: keep that for the unit's last character.
				s.flag[k-1] &^= fEndsZWJ
				if r == 0x200D {
					s.flag[k-1] |= fEndsZWJ
				}
				return
			}
		}
		var z uint8
		if r == 0x200D {
			z = fEndsZWJ
		}
		s.start = append(s.start, int32(i))
		s.typ = append(s.typ, ucd.LB_AL) // LB10: as U+0041
		s.flag = append(s.flag, z)
		return
	}
	s.start = append(s.start, int32(i))
	s.typ = append(s.typ, c)
	s.flag = append(s.flag, f)
}

// breaks applies rules LB3 to LB31 to the units, for a text of n characters.
func (s *Segmenter) breaks(dst []Break, n int) []Break {
	t, fl, st := s.typ, s.flag, s.start
	nu := len(t)

	class := func(i int) uint8 {
		if i < 0 || i >= nu {
			return none
		}
		return t[i]
	}
	// ea reports whether unit i is East Asian; a missing unit is not.
	ea := func(i int) bool { return i >= 0 && i < nu && fl[i]&fEA != 0 }
	akd := func(i int) bool { return class(i) == ucd.LB_AK || (i >= 0 && i < nu && fl[i]&fDotted != 0) }
	akdas := func(i int) bool { return akd(i) || class(i) == ucd.LB_AS }

	// State after the units before the boundary being decided.
	lns := uint8(none)    // class of the last unit that is not a space (SP)
	initialQuote := false // that unit is an initial quote that starts a quotation (LB15a)
	num := 0              // 1 after NU (SY|IS)*, 2 after NU (SY|IS)* (CL|CP) (LB25)
	ri := 0               // regional indicators just before the boundary (LB30a)

	for u := 1; u < nu; u++ {
		// Fold unit u-1 into the state.
		j := u - 1
		x := t[j]
		if x != ucd.LB_SP {
			lns = x
			initialQuote = false
			if x == ucd.LB_QU && fl[j]&fPi != 0 {
				switch class(j - 1) {
				case none, ucd.LB_BK, ucd.LB_CR, ucd.LB_LF, ucd.LB_NL, ucd.LB_OP, ucd.LB_QU, ucd.LB_GL, ucd.LB_SP, ucd.LB_ZW:
					initialQuote = true
				}
			}
		}
		switch {
		case x == ucd.LB_NU:
			num = 1
		case num == 1 && (x == ucd.LB_SY || x == ucd.LB_IS):
		case num == 1 && (x == ucd.LB_CL || x == ucd.LB_CP):
			num = 2
		default:
			num = 0
		}
		if x == ucd.LB_RI {
			ri++
		} else {
			ri = 0
		}

		p, c := x, t[u]
		p2 := class(u - 2)
		nx, nx2 := class(u+1), class(u+2)

		brk, mand := false, false
		switch {
		// Three pairs make most of the text. Each result is what the rules
		// below give for the pair whatever the state, so they come first:
		case p == ucd.LB_AL && c == ucd.LB_AL: // LB28; no rule before it applies
		case c == ucd.LB_SP && p != ucd.LB_BK && p != ucd.LB_CR && p != ucd.LB_LF && p != ucd.LB_NL: // LB7
		case p == ucd.LB_SP && c == ucd.LB_AL:
			// LB8 breaks after a ZW and its spaces; LB14 and LB15a keep a
			// space after an opening punctuation or an initial quote with
			// what follows; otherwise LB18 breaks after a space.
			brk = lns == ucd.LB_ZW || (lns != ucd.LB_OP && !initialQuote)
		case p == ucd.LB_BK: // LB4
			brk, mand = true, true
		case p == ucd.LB_CR && c == ucd.LB_LF: // LB5
		case p == ucd.LB_CR || p == ucd.LB_LF || p == ucd.LB_NL: // LB5
			brk, mand = true, true
		case c == ucd.LB_BK || c == ucd.LB_CR || c == ucd.LB_LF || c == ucd.LB_NL: // LB6
		case c == ucd.LB_SP || c == ucd.LB_ZW: // LB7
		case lns == ucd.LB_ZW: // LB8: a break follows ZW and the spaces after it
			brk = true
		case fl[j]&fEndsZWJ != 0: // LB8a
		case c == ucd.LB_WJ || p == ucd.LB_WJ: // LB11
		case p == ucd.LB_GL: // LB12
		case c == ucd.LB_GL && p != ucd.LB_SP && p != ucd.LB_BA && p != ucd.LB_HY && p != ucd.LB_HH: // LB12a
		case c == ucd.LB_CL || c == ucd.LB_CP || c == ucd.LB_EX || c == ucd.LB_SY: // LB13
		case lns == ucd.LB_OP: // LB14
		case initialQuote: // LB15a
		case c == ucd.LB_QU && fl[u]&fPf != 0 && quoteEnds(nx): // LB15b
		case p == ucd.LB_SP && c == ucd.LB_IS && nx == ucd.LB_NU: // LB15c
			brk = true
		case c == ucd.LB_IS: // LB15d
		case (lns == ucd.LB_CL || lns == ucd.LB_CP) && c == ucd.LB_NS: // LB16
		case lns == ucd.LB_B2 && c == ucd.LB_B2: // LB17
		case p == ucd.LB_SP: // LB18
			brk = true
		case c == ucd.LB_QU && fl[u]&fPi == 0: // LB19
		case p == ucd.LB_QU && fl[j]&fPf == 0: // LB19
		case c == ucd.LB_QU && !ea(j): // LB19a
		case c == ucd.LB_QU && !ea(u+1): // LB19a
		case p == ucd.LB_QU && !ea(u): // LB19a
		case p == ucd.LB_QU && !ea(u-2): // LB19a
		case c == ucd.LB_CB || p == ucd.LB_CB: // LB20
			brk = true
		case (p == ucd.LB_HY || p == ucd.LB_HH) && (c == ucd.LB_AL || c == ucd.LB_HL) && hyphenStart(p2): // LB20a
		case c == ucd.LB_BA || c == ucd.LB_HH || c == ucd.LB_HY || c == ucd.LB_NS: // LB21
		case p == ucd.LB_BB: // LB21
		case (p == ucd.LB_HY || p == ucd.LB_HH) && p2 == ucd.LB_HL && c != ucd.LB_HL: // LB21a
		case p == ucd.LB_SY && c == ucd.LB_HL: // LB21b
		case c == ucd.LB_IN: // LB22
		case (p == ucd.LB_AL || p == ucd.LB_HL) && c == ucd.LB_NU: // LB23
		case p == ucd.LB_NU && (c == ucd.LB_AL || c == ucd.LB_HL): // LB23
		case p == ucd.LB_PR && (c == ucd.LB_ID || c == ucd.LB_EB || c == ucd.LB_EM): // LB23a
		case (p == ucd.LB_ID || p == ucd.LB_EB || p == ucd.LB_EM) && c == ucd.LB_PO: // LB23a
		case (p == ucd.LB_PR || p == ucd.LB_PO) && (c == ucd.LB_AL || c == ucd.LB_HL): // LB24
		case (p == ucd.LB_AL || p == ucd.LB_HL) && (c == ucd.LB_PR || c == ucd.LB_PO): // LB24
		case num > 0 && (c == ucd.LB_PO || c == ucd.LB_PR): // LB25
		case (p == ucd.LB_PO || p == ucd.LB_PR) && c == ucd.LB_OP && (nx == ucd.LB_NU || (nx == ucd.LB_IS && nx2 == ucd.LB_NU)): // LB25
		case (p == ucd.LB_PO || p == ucd.LB_PR || p == ucd.LB_HY || p == ucd.LB_IS) && c == ucd.LB_NU: // LB25
		case num == 1 && c == ucd.LB_NU: // LB25
		case p == ucd.LB_JL && (c == ucd.LB_JL || c == ucd.LB_JV || c == ucd.LB_H2 || c == ucd.LB_H3): // LB26
		case (p == ucd.LB_JV || p == ucd.LB_H2) && (c == ucd.LB_JV || c == ucd.LB_JT): // LB26
		case (p == ucd.LB_JT || p == ucd.LB_H3) && c == ucd.LB_JT: // LB26
		case isKorean(p) && c == ucd.LB_PO: // LB27
		case p == ucd.LB_PR && isKorean(c): // LB27
		case (p == ucd.LB_AL || p == ucd.LB_HL) && (c == ucd.LB_AL || c == ucd.LB_HL): // LB28
		case p == ucd.LB_AP && (akd(u) || c == ucd.LB_AS): // LB28a
		case akdas(j) && (c == ucd.LB_VF || c == ucd.LB_VI): // LB28a
		case p == ucd.LB_VI && akdas(u-2) && akd(u): // LB28a
		case akdas(j) && akdas(u) && nx == ucd.LB_VF: // LB28a
		case p == ucd.LB_IS && (c == ucd.LB_AL || c == ucd.LB_HL): // LB29
		case (p == ucd.LB_AL || p == ucd.LB_HL || p == ucd.LB_NU) && c == ucd.LB_OP && !ea(u): // LB30
		case p == ucd.LB_CP && !ea(j) && (c == ucd.LB_AL || c == ucd.LB_HL || c == ucd.LB_NU): // LB30
		case p == ucd.LB_RI && c == ucd.LB_RI && ri%2 == 1: // LB30a
		case (p == ucd.LB_EB || fl[j]&fCnPict != 0) && c == ucd.LB_EM: // LB30b
		default: // LB31
			brk = true
		}
		if brk {
			dst = append(dst, Break{int(st[u]), mand})
		}
	}
	last := t[nu-1]
	return append(dst, Break{n, last == ucd.LB_BK || last == ucd.LB_CR || last == ucd.LB_LF || last == ucd.LB_NL}) // LB3
}

func isKorean(c uint8) bool {
	return c == ucd.LB_JL || c == ucd.LB_JV || c == ucd.LB_JT || c == ucd.LB_H2 || c == ucd.LB_H3
}

// quoteEnds reports whether class c, the unit after a final quote, lets the
// quote count as closing (LB15b); none stands for the end of the text.
func quoteEnds(c uint8) bool {
	switch c {
	case none, ucd.LB_SP, ucd.LB_GL, ucd.LB_WJ, ucd.LB_CL, ucd.LB_QU, ucd.LB_CP, ucd.LB_EX, ucd.LB_IS, ucd.LB_SY,
		ucd.LB_BK, ucd.LB_CR, ucd.LB_LF, ucd.LB_NL, ucd.LB_ZW:
		return true
	}
	return false
}

// hyphenStart reports whether class c (none for the start of the text) may
// precede a word-initial hyphen (LB20a).
func hyphenStart(c uint8) bool {
	switch c {
	case none, ucd.LB_BK, ucd.LB_CR, ucd.LB_LF, ucd.LB_NL, ucd.LB_SP, ucd.LB_ZW, ucd.LB_CB, ucd.LB_GL:
		return true
	}
	return false
}
