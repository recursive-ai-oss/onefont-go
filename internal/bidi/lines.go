package bidi

import "recursiveai.org/go/onefont/internal/ucd"

// paraAt returns the index of the paragraph that contains rune i.
func (r *Resolver) paraAt(i int) int {
	lo, hi := 0, len(r.paras)
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if r.paras[m].End <= i {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

// LineLevels returns the levels of the line text[start:end] after rule L1
// (append to dst[:0]): segment and paragraph separators, and white space and
// isolate formatting characters before them or at the end of the line, go
// back to their paragraph's level. Characters removed by rule X9 keep the
// level Removed. A line lies within one paragraph; levels of a line that
// spans several are still computed paragraph by paragraph.
//
// start and end are clamped to the text.
func (r *Resolver) LineLevels(dst []Level, start, end int) []Level {
	start, end = clamp(start, end, len(r.text))
	dst = append(dst[:0], r.levels[start:end]...)
	if start == end {
		return dst
	}
	pi := r.paraAt(end - 1)
	trailing := true
	for i := end - 1; i >= start; i-- {
		for r.paras[pi].Start > i {
			pi--
		}
		c := r.orig[i]
		switch {
		case c == ucd.BC_S || c == ucd.BC_B:
			dst[i-start] = r.paras[pi].Level
			trailing = true
		case c == ucd.BC_WS || isInitiator(c) || c == ucd.BC_PDI:
			if trailing {
				dst[i-start] = r.paras[pi].Level
			}
		case isRemoved(c):
			// Removed characters are invisible to the rule.
		default:
			trailing = false
		}
	}
	return dst
}

func clamp(start, end, n int) (int, int) {
	start = max(0, min(start, n))
	end = max(start, min(end, n))
	return start, end
}

// VisualOrder appends to dst[:0] the indices of the characters of the line
// text[start:end] in visual order, left to right, after rules L1 and L2.
// Characters removed by rule X9 are left out. start and end are clamped to
// the text.
func (r *Resolver) VisualOrder(dst []int, start, end int) []int {
	r.lineBuf = r.LineLevels(r.lineBuf, start, end)
	start, _ = clamp(start, end, len(r.text))
	dst = dst[:0]
	lv := r.levelScratch(len(r.lineBuf))[:0]
	var hi, lowOdd Level = 0, MaxDepth + 2
	for i, l := range r.lineBuf {
		if l == Removed {
			continue
		}
		dst = append(dst, start+i)
		lv = append(lv, l)
		hi = max(hi, l)
		if l&1 == 1 {
			lowOdd = min(lowOdd, l)
		}
	}
	// L2: from the highest level down to the lowest odd level, reverse every
	// maximal run of characters at that level or higher.
	for l := hi; l >= lowOdd && l > 0; l-- {
		for i := 0; i < len(lv); i++ {
			if lv[i] < l {
				continue
			}
			j := i
			for j < len(lv) && lv[j] >= l {
				j++
			}
			for a, b := i, j-1; a < b; a, b = a+1, b-1 {
				dst[a], dst[b] = dst[b], dst[a]
				lv[a], lv[b] = lv[b], lv[a]
			}
			i = j
		}
	}
	return dst
}

func (r *Resolver) levelScratch(n int) []Level {
	if cap(r.lvBuf) < n {
		r.lvBuf = make([]Level, n)
	}
	return r.lvBuf[:n]
}
