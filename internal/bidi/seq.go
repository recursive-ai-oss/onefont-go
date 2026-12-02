package bidi

import (
	"slices"

	"recursiveai.org/go/onefont/internal/ucd"
)

// canonicalBracket maps the two brackets with canonical equivalents onto
// their equivalents so that U+2329 pairs with U+3009 and U+232A with U+3008
// (BD16).
func canonicalBracket(c rune) rune {
	switch c {
	case 0x2329:
		return 0x3008
	case 0x232A:
		return 0x3009
	}
	return c
}

func isNI(c class) bool {
	switch c {
	case ucd.BC_B, ucd.BC_S, ucd.BC_WS, ucd.BC_ON, ucd.BC_FSI, ucd.BC_LRI, ucd.BC_RLI, ucd.BC_PDI:
		return true
	}
	return false
}

// strongDir returns the direction a resolved character counts as for N0 to
// N2: L is left to right; R, EN and AN are right to left; anything else has
// none (BC_ON).
func strongDir(c class) class {
	switch c {
	case ucd.BC_L:
		return ucd.BC_L
	case ucd.BC_R, ucd.BC_EN, ucd.BC_AN:
		return ucd.BC_R
	}
	return ucd.BC_ON
}

// resolveSequence applies the weak, neutral and implicit rules to the
// isolating run sequence in r.seq, whose runs are all at explicit level lvl.
// s is the start of the paragraph.
func (r *Resolver) resolveSequence(s int, lvl Level, sos, eos class) {
	n := len(r.seq)
	cls := grow(r.seqCls, n)
	r.seqCls = cls
	pre := grow(r.seqOrig, n)
	r.seqOrig = pre
	for k, p := range r.seq {
		cls[k] = r.cls[p]
		pre[k] = r.cls[p]
	}

	// W1: a nonspacing mark takes the type of the previous character, or ON
	// after an isolate initiator or PDI.
	prev := sos
	for k, c := range cls {
		if c == ucd.BC_NSM {
			if isInitiator(prev) || prev == ucd.BC_PDI {
				c = ucd.BC_ON
			} else {
				c = prev
			}
			cls[k] = c
		}
		prev = c
	}
	// W2: EN after AL becomes AN. W3: AL becomes R.
	strong := sos
	for k, c := range cls {
		switch c {
		case ucd.BC_L, ucd.BC_R, ucd.BC_AL:
			strong = c
		case ucd.BC_EN:
			if strong == ucd.BC_AL {
				cls[k] = ucd.BC_AN
			}
		}
	}
	for k, c := range cls {
		if c == ucd.BC_AL {
			cls[k] = ucd.BC_R
		}
	}
	// W4: a single separator between two numbers of the same type joins them.
	for k := 1; k+1 < n; k++ {
		switch cls[k] {
		case ucd.BC_ES:
			if cls[k-1] == ucd.BC_EN && cls[k+1] == ucd.BC_EN {
				cls[k] = ucd.BC_EN
			}
		case ucd.BC_CS:
			if (cls[k-1] == ucd.BC_EN || cls[k-1] == ucd.BC_AN) && cls[k+1] == cls[k-1] {
				cls[k] = cls[k-1]
			}
		}
	}
	// W5: a run of ET next to an EN becomes EN.
	for k := 0; k < n; k++ {
		if cls[k] != ucd.BC_ET {
			continue
		}
		e := k
		for e < n && cls[e] == ucd.BC_ET {
			e++
		}
		if (k > 0 && cls[k-1] == ucd.BC_EN) || (e < n && cls[e] == ucd.BC_EN) {
			for j := k; j < e; j++ {
				cls[j] = ucd.BC_EN
			}
		}
		k = e - 1
	}
	// W6: remaining separators and terminators become ON.
	for k, c := range cls {
		if c == ucd.BC_ES || c == ucd.BC_ET || c == ucd.BC_CS {
			cls[k] = ucd.BC_ON
		}
	}
	// W7: EN after L (the last strong type) becomes L.
	strong = sos
	for k, c := range cls {
		switch c {
		case ucd.BC_L, ucd.BC_R:
			strong = c
		case ucd.BC_EN:
			if strong == ucd.BC_L {
				cls[k] = ucd.BC_L
			}
		}
	}

	e := dirOf(lvl)
	r.pairBrackets(cls)
	r.resolveBrackets(cls, pre, sos, e)

	// N1 and N2: neutrals between like directions take it, others take the
	// embedding direction.
	for k := 0; k < n; k++ {
		if !isNI(cls[k]) {
			continue
		}
		end := k
		for end < n && isNI(cls[end]) {
			end++
		}
		before, after := sos, eos
		if k > 0 {
			before = strongDir(cls[k-1])
		}
		if end < n {
			after = strongDir(cls[end])
		}
		d := e
		if before == after {
			d = before
		}
		for j := k; j < end; j++ {
			cls[j] = d
		}
		k = end - 1
	}

	// I1 and I2.
	for k, c := range cls {
		l := lvl
		if lvl&1 == 0 {
			switch c {
			case ucd.BC_R:
				l++
			case ucd.BC_AN, ucd.BC_EN:
				l += 2
			}
		} else if c == ucd.BC_L || c == ucd.BC_EN || c == ucd.BC_AN {
			l++
		}
		r.res[int(r.seq[k])-s] = l
	}
}

// pairBrackets finds the bracket pairs of the sequence (BD16), sorted by
// the position of the opening bracket, into r.pairs.
func (r *Resolver) pairBrackets(cls []class) {
	r.pairs = r.pairs[:0]
	depth := 0
	for k, p := range r.seq {
		if cls[k] != ucd.BC_ON {
			continue
		}
		ch := r.text[p]
		b, ok := ucd.BracketOf(ch)
		if !ok {
			continue
		}
		if b.Open {
			if depth == maxBracketDepth {
				break // BD16: stop when the stack is full
			}
			r.opens[depth] = openBracket{canonicalBracket(b.Pair), int32(k)}
			depth++
			continue
		}
		c := canonicalBracket(ch)
		for d := depth - 1; d >= 0; d-- {
			if r.opens[d].pair == c {
				r.pairs = append(r.pairs, bracketPair{r.opens[d].at, int32(k)})
				depth = d
				break
			}
		}
	}
	slices.SortFunc(r.pairs, func(a, b bracketPair) int { return int(a.open) - int(b.open) })
}

// resolveBrackets applies rule N0 to the pairs found by pairBrackets. pre
// holds the types the characters had before rule W1.
func (r *Resolver) resolveBrackets(cls, pre []class, sos, e class) {
	n := len(cls)
	for _, pr := range r.pairs {
		sawE, sawO := false, false
		for k := pr.open + 1; k < pr.close; k++ {
			d := strongDir(cls[k])
			if d == e {
				sawE = true
				break
			} else if d != ucd.BC_ON {
				sawO = true
			}
		}
		var set class
		switch {
		case sawE:
			set = e // N0 b
		case sawO:
			// N0 c: the context before the opening bracket decides.
			ctx := sos
			for k := pr.open - 1; k >= 0; k-- {
				if d := strongDir(cls[k]); d != ucd.BC_ON {
					ctx = d
					break
				}
			}
			if ctx != e {
				set = ctx // N0 c1: the opposite direction
			} else {
				set = e // N0 c2
			}
		default:
			continue // N0 d
		}
		for _, k := range [2]int32{pr.open, pr.close} {
			cls[k] = set
			// Nonspacing marks after a bracket follow it.
			for j := int(k) + 1; j < n && pre[j] == ucd.BC_NSM; j++ {
				cls[j] = set
			}
		}
	}
}
