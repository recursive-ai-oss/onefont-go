package otlayout

import "math/bits"

// applyGSUBSubtable applies one GSUB subtable (lookup types 1-6 and 8; the
// extension type 7 is unwrapped before this) at the current glyph.
func (c *ctx) applyGSUBSubtable(typ int, st []byte) bool {
	b := c.b
	if b.idx >= b.Len() {
		return false
	}
	switch typ {
	case 1:
		return c.gsubSingle(st)
	case 2:
		return c.gsubMultiple(st)
	case 3:
		return c.gsubAlternate(st)
	case 4:
		return c.gsubLigature(st)
	case 5:
		return c.applyContext(st, false)
	case 6:
		return c.applyContext(st, true)
	case 8:
		return c.gsubReverse(st)
	}
	return false
}

// gsubSingle is lookup type 1, SingleSubst formats 1 (delta) and 2 (array).
func (c *ctx) gsubSingle(st []byte) bool {
	b := c.b
	id := b.ID[b.idx]
	ci := coverageIndex(subAt(st, 2), id)
	if ci < 0 {
		return false
	}
	var gid uint32
	switch u16(st, 0) {
	case 1:
		gid = uint32(int(id)+i16(st, 4)) & 0xFFFF
	case 2:
		if ci >= u16(st, 4) {
			return false
		}
		gid = uint32(u16(st, 6+2*ci))
	default:
		return false
	}
	c.replaceGlyph(gid, 0, 0)
	return true
}

// gsubMultiple is lookup type 2, MultipleSubst format 1. An empty sequence
// deletes the glyph, which the specification forbids but fonts rely on.
func (c *ctx) gsubMultiple(st []byte) bool {
	b := c.b
	if u16(st, 0) != 1 {
		return false
	}
	ci := coverageIndex(subAt(st, 2), b.ID[b.idx])
	if ci < 0 || ci >= u16(st, 4) {
		return false
	}
	seq := subAt(st, 6+2*ci)
	n := u16(seq, 0)
	if 2+2*n > len(seq) {
		return false
	}
	switch n {
	case 0:
		b.ensureOut()
		b.idx++
		return true
	case 1:
		c.replaceGlyph(uint32(u16(seq, 2)), 0, 0)
		return true
	}
	if b.combined()+n-1 > c.maxLen {
		b.Overflow = true
		return false
	}
	b.ensureOut()
	// Glyphs split from a ligature become bases that remember which
	// component of it they are, so marks keep following the right one.
	isLig := b.Props[b.idx]&PropLigature != 0
	var ligID uint16
	var class uint32
	if isLig {
		ligID = b.allocLigID()
		class = PropBase
	}
	for j := range n {
		b.out.push(&b.Glyphs, b.idx)
		last := b.out.Len() - 1
		gid := uint32(u16(seq, 2+2*j))
		b.out.ID[last] = gid
		c.setSubstProps(&b.out, last, gid, PropMultiplied, class)
		if ligID != 0 {
			b.out.LigID[last] = ligID
			b.out.LigComp[last] = uint8(min(j+1, 255))
		}
	}
	b.idx++
	return true
}

// gsubAlternate is lookup type 3, AlternateSubst format 1. The feature value
// of the glyph, counted from 1, picks the alternate.
func (c *ctx) gsubAlternate(st []byte) bool {
	b := c.b
	if u16(st, 0) != 1 || c.mask == 0 {
		return false
	}
	ci := coverageIndex(subAt(st, 2), b.ID[b.idx])
	if ci < 0 || ci >= u16(st, 4) {
		return false
	}
	set := subAt(st, 6+2*ci)
	n := u16(set, 0)
	if 2+2*n > len(set) {
		return false
	}
	v := int((b.Mask[b.idx] & c.mask) >> uint(bits.TrailingZeros32(c.mask)))
	if v == 0 || v > n {
		return false
	}
	c.replaceGlyph(uint32(u16(set, 2+2*(v-1))), 0, 0)
	return true
}

// gsubLigature is lookup type 4, LigatureSubst format 1.
func (c *ctx) gsubLigature(st []byte) bool {
	b := c.b
	if u16(st, 0) != 1 {
		return false
	}
	ci := coverageIndex(subAt(st, 2), b.ID[b.idx])
	if ci < 0 || ci >= u16(st, 4) {
		return false
	}
	set := subAt(st, 6+2*ci)
	for k := range u16(set, 0) {
		lig := subAt(set, 2+2*k)
		cnt := u16(lig, 2)
		if lig == nil || cnt < 1 || cnt > maxContext || 4+2*(cnt-1) > len(lig) {
			// A set of thousands of broken entries costs work too.
			if c.ops--; c.ops < 0 {
				break
			}
			continue
		}
		gid := uint32(u16(lig, 0))
		if cnt == 1 {
			c.replaceGlyph(gid, PropLigated|PropLigatureSubst, 0)
			return true
		}
		m := matcher{kind: matchGlyph, arr: sub(lig, 4)}
		var pos [maxContext]int
		if _, ok := c.matchInput(&m, cnt, &pos); !ok {
			continue
		}
		c.ligate(gid, &pos, cnt)
		return true
	}
	return false
}

// ligate replaces the matched components pos[0:n] with one glyph. Glyphs
// that were skipped between components (marks) stay after it, and take the
// component they followed so GPOS attaches them to the right part. A
// sequence of a base and marks only is not a true ligature: it keeps the
// base's class and clusters.
func (c *ctx) ligate(gid uint32, pos *[maxContext]int, n int) {
	b := c.b
	in := &b.Glyphs
	start := b.idx
	isBase := in.Props[start]&PropBase != 0
	isMarkLig := in.Props[start]&PropMark != 0
	for i := 1; i < n; i++ {
		if in.Props[pos[i]]&PropMark == 0 {
			isBase, isMarkLig = false, false
			break
		}
	}
	isLig := !isBase && !isMarkLig
	var ligID uint16
	if isLig {
		ligID = b.allocLigID()
	}
	lastID := in.LigID[start]
	lastNum := b.numComps(start)
	comps := lastNum
	b.ensureOut()
	if isLig || isMarkLig {
		old := in.Cluster[start]
		c.ops -= mergeClusters(in.Cluster, start, start, pos[n-1]+1)
		if lo := in.Cluster[start]; lo != old {
			for j := b.out.Len() - 1; j >= 0 && b.out.Cluster[j] == old; j-- {
				b.out.Cluster[j] = lo
				c.ops--
			}
		}
	}
	extra, class := PropLigatureSubst, uint32(0)
	if isLig {
		extra, class = extra|PropLigated, PropLigature
	}
	b.out.push(in, start)
	last := b.out.Len() - 1
	b.out.ID[last] = gid
	c.setSubstProps(&b.out, last, gid, extra, class)
	if isLig {
		b.out.LigID[last] = ligID
		b.out.LigComp[last] = uint8(min(comps, 255))
	}
	b.idx++
	for i := 1; i < n; i++ {
		for b.idx < pos[i] {
			if isLig {
				this := int(b.markComp(b.idx))
				if this == 0 {
					this = lastNum
				}
				in.LigID[b.idx] = ligID
				in.LigComp[b.idx] = uint8(min(comps-lastNum+min(this, lastNum), 255))
				// A mark that was itself a ligature now follows a component of
				// this one; its own ligature state no longer counts.
				in.Props[b.idx] &^= PropLigated
			}
			b.nextGlyph()
		}
		lastID = in.LigID[b.idx]
		lastNum = b.numComps(b.idx)
		comps += lastNum
		b.idx++
	}
	if !isMarkLig && lastID != 0 {
		for j := b.idx; j < in.Len() && in.Props[j]&PropMark != 0; j++ {
			if in.LigID[j] != lastID {
				break
			}
			this := int(b.markComp(j))
			if this == 0 {
				break
			}
			in.LigID[j] = ligID
			in.LigComp[j] = uint8(min(comps-lastNum+min(this, lastNum), 255))
			in.Props[j] &^= PropLigated
		}
	}
}

// gsubReverse is lookup type 8, ReverseChainSingleSubst format 1. It runs
// only as the top-level pass, from the end of the buffer.
func (c *ctx) gsubReverse(st []byte) bool {
	b := c.b
	if !c.reverse || c.nest > 0 || u16(st, 0) != 1 {
		return false
	}
	ci := coverageIndex(subAt(st, 2), b.ID[b.idx])
	if ci < 0 {
		return false
	}
	btc := u16(st, 4)
	p := 6 + 2*btc
	lac := u16(st, p)
	q := p + 2 + 2*lac
	nsub := u16(st, q)
	if ci >= nsub || q+2+2*nsub > len(st) {
		return false
	}
	bt := matcher{kind: matchCoverage, arr: sub(st, 6), base: st}
	la := matcher{kind: matchCoverage, arr: sub(st, p+2), base: st}
	i := b.idx
	for k := range lac {
		if i = c.next(&b.Glyphs, i, &la, k, true, 0); i < 0 {
			return false
		}
	}
	i = b.idx
	for k := range btc {
		if i = c.prev(&b.Glyphs, i, &bt, k, true, 0); i < 0 {
			return false
		}
	}
	gid := uint32(u16(st, q+2+2*ci))
	b.ID[b.idx] = gid
	c.setSubstProps(&b.Glyphs, b.idx, gid, 0, 0)
	return true
}
