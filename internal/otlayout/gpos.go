package otlayout

import "math/bits"

// applyGPOSSubtable applies one GPOS subtable (lookup types 1-8; the
// extension type 9 is unwrapped before this) at the current glyph. Each
// subtable that applies sets the buffer index of the glyph to try next.
func (c *ctx) applyGPOSSubtable(typ int, st []byte) bool {
	if c.b.idx >= c.b.Len() {
		return false
	}
	switch typ {
	case 1:
		return c.gposSingle(st)
	case 2:
		return c.gposPair(st)
	case 3:
		return c.gposCursive(st)
	case 4:
		return c.gposMarkBase(st)
	case 5:
		return c.gposMarkLig(st)
	case 6:
		return c.gposMarkMark(st)
	case 7:
		return c.applyContext(st, false)
	case 8:
		return c.applyContext(st, true)
	}
	return false
}

// valueSize is the byte size of a ValueRecord with the given ValueFormat.
func valueSize(format int) int { return 2 * bits.OnesCount8(uint8(format)) }

// applyValue adds the ValueRecord at vr to glyph i. Device and variation
// index tables are not applied; the y advance is for vertical text only.
func (c *ctx) applyValue(i int, vr []byte, format int) {
	b := c.b
	o := 0
	if format&0x01 != 0 {
		b.Dx[i] += int32(i16(vr, o))
		o += 2
	}
	if format&0x02 != 0 {
		b.Dy[i] += int32(i16(vr, o))
		o += 2
	}
	if format&0x04 != 0 {
		b.Ax[i] += int32(i16(vr, o))
	}
}

// gposSingle is lookup type 1, SinglePos formats 1 and 2.
func (c *ctx) gposSingle(st []byte) bool {
	b := c.b
	ci := coverageIndex(subAt(st, 2), b.ID[b.idx])
	if ci < 0 {
		return false
	}
	vf := u16(st, 4)
	switch u16(st, 0) {
	case 1:
		c.applyValue(b.idx, sub(st, 6), vf)
	case 2:
		if ci >= u16(st, 6) {
			return false
		}
		c.applyValue(b.idx, sub(st, 8+ci*valueSize(vf)), vf)
	default:
		return false
	}
	b.idx++
	return true
}

// gposPair is lookup type 2, PairPos formats 1 (glyph pairs) and 2 (class
// pairs). The second glyph is the next one the lookup flags do not skip.
func (c *ctx) gposPair(st []byte) bool {
	b := c.b
	first := b.ID[b.idx]
	ci := coverageIndex(subAt(st, 2), first)
	if ci < 0 {
		return false
	}
	vf1, vf2 := u16(st, 4), u16(st, 6)
	s1, s2 := valueSize(vf1), valueSize(vf2)
	j := c.next(&b.Glyphs, b.idx, nil, 0, false, 0)
	if j < 0 {
		return false
	}
	second := b.ID[j]
	var rec []byte
	switch u16(st, 0) {
	case 1:
		if ci >= u16(st, 8) {
			return false
		}
		set := subAt(st, 10+2*ci)
		n := u16(set, 0)
		size := 2 + s1 + s2
		if 2+n*size > len(set) {
			n = max(0, (len(set)-2)/size)
		}
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			g := uint32(u16(set, 2+m*size))
			switch {
			case second < g:
				hi = m
			case second > g:
				lo = m + 1
			default:
				rec = sub(set, 2+m*size+2)
				lo = hi
			}
		}
		if rec == nil {
			return false
		}
	case 2:
		c1, c2 := u16(st, 12), u16(st, 14)
		k1 := classOf(subAt(st, 8), first)
		k2 := classOf(subAt(st, 10), second)
		if k1 >= c1 || k2 >= c2 {
			return false
		}
		off := 16 + (k1*c2+k2)*(s1+s2)
		if off+s1+s2 > len(st) {
			return false
		}
		rec = sub(st, off)
	default:
		return false
	}
	c.applyValue(b.idx, rec, vf1)
	c.applyValue(j, sub(rec, s1), vf2)
	if vf2 != 0 {
		j++
	}
	b.idx = j
	return true
}

// anchor reads an Anchor table (formats 1 to 3). Contour points and device
// tables are ignored: only the design coordinates are used.
func anchor(a []byte) (x, y int, ok bool) {
	if a == nil {
		return 0, 0, false
	}
	if f := u16(a, 0); f < 1 || f > 3 || len(a) < 6 {
		return 0, 0, false
	}
	return i16(a, 2), i16(a, 4), true
}

// gposCursive is lookup type 3, CursivePos format 1: the exit anchor of the
// previous glyph meets the entry anchor of this one.
func (c *ctx) gposCursive(st []byte) bool {
	b := c.b
	if u16(st, 0) != 1 {
		return false
	}
	i := b.idx
	ci := coverageIndex(subAt(st, 2), b.ID[i])
	if ci < 0 || ci >= u16(st, 4) {
		return false
	}
	ex, ey, ok := anchor(subAt(st, 6+4*ci))
	if !ok {
		return false
	}
	j := c.prev(&b.Glyphs, i, nil, 0, false, 0)
	if j < 0 {
		return false
	}
	pi := coverageIndex(subAt(st, 2), b.ID[j])
	if pi < 0 || pi >= u16(st, 4) {
		return false
	}
	xx, xy, ok := anchor(subAt(st, 6+4*pi+2))
	if !ok {
		return false
	}
	// Advance the previous glyph to the exit anchor and pull this one back
	// by its entry anchor; with right-to-left text the later glyph sits to
	// the left, so the roles of the advances swap.
	if b.Dir == RTL {
		d := int32(xx) + b.Dx[j]
		b.Ax[j] -= d
		b.Dx[j] -= d
		b.Ax[i] = int32(ex) + b.Dx[i]
	} else {
		b.Ax[j] = int32(xx) + b.Dx[j]
		d := int32(ex) + b.Dx[i]
		b.Ax[i] -= d
		b.Dx[i] -= d
	}
	// The vertical offset is resolved later along the attachment chain. With
	// the RightToLeft lookup flag the earlier glyph is the child.
	child, parent, dy := i, j, int32(xy-ey)
	if c.flag&lookupFlagRTL != 0 {
		child, parent, dy = j, i, -dy
	}
	b.Dy[child] = dy
	b.AttachType[child] = AttachCursive
	b.AttachChain[child] = int32(parent - child)
	b.idx = i + 1
	return true
}

// markAnchor returns the anchor and class of mark mi in a MarkArray.
func markAnchor(ma []byte, mi int) (class, x, y int, ok bool) {
	if mi >= u16(ma, 0) {
		return 0, 0, 0, false
	}
	class = u16(ma, 2+4*mi)
	x, y, ok = anchor(subAt(ma, 2+4*mi+2))
	return
}

// findBase walks back from the current mark over marks to the glyph it
// attaches to.
func (c *ctx) findBase() int {
	b := c.b
	sf, sm := c.flag, c.markSet
	c.flag, c.markSet = int(PropMark), 0 // the IgnoreMarks flag
	j := c.prev(&b.Glyphs, b.idx, nil, 0, false, 0)
	c.flag, c.markSet = sf, sm
	return j
}

func (c *ctx) attachMark(base, dx, dy int) {
	b := c.b
	i := b.idx
	b.Dx[i], b.Dy[i] = int32(dx), int32(dy)
	b.AttachType[i] = AttachMark
	b.AttachChain[i] = int32(base - i)
	b.idx = i + 1
}

// gposMarkBase is lookup type 4, MarkBasePos format 1.
func (c *ctx) gposMarkBase(st []byte) bool {
	b := c.b
	if u16(st, 0) != 1 {
		return false
	}
	mi := coverageIndex(subAt(st, 2), b.ID[b.idx])
	if mi < 0 {
		return false
	}
	j := c.findBase()
	if j < 0 {
		return false
	}
	bi := coverageIndex(subAt(st, 4), b.ID[j])
	if bi < 0 {
		return false
	}
	mcc := u16(st, 6)
	class, mx, my, ok := markAnchor(subAt(st, 8), mi)
	if !ok || class >= mcc {
		return false
	}
	ba := subAt(st, 10)
	if bi >= u16(ba, 0) {
		return false
	}
	bx, by, ok := anchor(subAt(ba, 2+2*(bi*mcc+class)))
	if !ok {
		return false
	}
	c.attachMark(j, bx-mx, by-my)
	return true
}

// gposMarkLig is lookup type 5, MarkLigPos format 1: the mark attaches to
// the ligature component it followed before the ligature formed.
func (c *ctx) gposMarkLig(st []byte) bool {
	b := c.b
	if u16(st, 0) != 1 {
		return false
	}
	i := b.idx
	mi := coverageIndex(subAt(st, 2), b.ID[i])
	if mi < 0 {
		return false
	}
	j := c.findBase()
	if j < 0 {
		return false
	}
	li := coverageIndex(subAt(st, 4), b.ID[j])
	if li < 0 {
		return false
	}
	mcc := u16(st, 6)
	class, mx, my, ok := markAnchor(subAt(st, 8), mi)
	if !ok || class >= mcc {
		return false
	}
	la := subAt(st, 10)
	if li >= u16(la, 0) {
		return false
	}
	att := subAt(la, 2+2*li)
	comps := u16(att, 0)
	if comps == 0 {
		return false
	}
	comp := comps - 1
	if id, mc := b.LigID[i], int(b.markComp(i)); id != 0 && mc > 0 && id == b.LigID[j] {
		comp = min(comps, mc) - 1
	}
	bx, by, ok := anchor(subAt(att, 2+2*(comp*mcc+class)))
	if !ok {
		return false
	}
	c.attachMark(j, bx-mx, by-my)
	return true
}

// gposMarkMark is lookup type 6, MarkMarkPos format 1: a mark attaches to
// the mark before it, when both belong to the same ligature component.
func (c *ctx) gposMarkMark(st []byte) bool {
	b := c.b
	if u16(st, 0) != 1 {
		return false
	}
	i := b.idx
	mi := coverageIndex(subAt(st, 2), b.ID[i])
	if mi < 0 {
		return false
	}
	sf, sm := c.flag, c.markSet
	c.flag &^= int(PropClassMask) // the ignore flags go; filtering stays
	j := c.prev(&b.Glyphs, i, nil, 0, false, 0)
	c.flag, c.markSet = sf, sm
	if j < 0 || b.Props[j]&PropMark == 0 {
		return false
	}
	id1, id2 := b.LigID[i], b.LigID[j]
	c1, c2 := b.markComp(i), b.markComp(j)
	switch {
	case id1 == id2:
		if id1 != 0 && c1 != c2 {
			return false
		}
	case (id1 > 0 && c1 == 0) || (id2 > 0 && c2 == 0):
	default:
		return false
	}
	bi := coverageIndex(subAt(st, 4), b.ID[j])
	if bi < 0 {
		return false
	}
	mcc := u16(st, 6)
	class, mx, my, ok := markAnchor(subAt(st, 8), mi)
	if !ok || class >= mcc {
		return false
	}
	m2 := subAt(st, 10)
	if bi >= u16(m2, 0) {
		return false
	}
	bx, by, ok := anchor(subAt(m2, 2+2*(bi*mcc+class)))
	if !ok {
		return false
	}
	c.attachMark(j, bx-mx, by-my)
	return true
}
