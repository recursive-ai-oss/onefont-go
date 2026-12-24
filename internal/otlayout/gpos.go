package otlayout

import (
	"math"
	"math/bits"
)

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

// deviceDelta reads the Device table dev of a value record or anchor and
// returns its adjustment in font units. Only the VariationIndex form
// (deltaFormat 0x8000) counts: it names a row of the GDEF item variation
// store, scaled at the plan's coordinates. The pixel-size forms (delta
// formats 1 to 3) adjust a glyph for one rendering size in whole pixels; the
// output here is unhinted font units at no particular size, so they are
// ignored.
func (c *ctx) deviceDelta(dev []byte) int32 {
	if !c.varOn || len(dev) < 6 || u16(dev, 4) != 0x8000 {
		return 0
	}
	st := c.gdef.VarStore()
	if st == nil {
		return 0
	}
	// A delta costs as much as the font gives its row regions.
	n := st.NumRegions(u16(dev, 0))
	c.ops -= n / 16
	if c.ops < 0 || !c.b.sumRow(n) {
		return 0
	}
	return int32(math.Floor(st.Delta(u16(dev, 0), u16(dev, 2), c.coords) + 0.5))
}

// applyValue adds the ValueRecord at vr to glyph i. parent is the table the
// record sits in: its device table offsets count from there (GPOS,
// "ValueRecord"). The y advance is for vertical text only.
func (c *ctx) applyValue(i int, vr, parent []byte, format int) {
	b := c.b
	o := 0
	var f [8]int // the record's fields in format-bit order
	for bit := range 8 {
		if format&(1<<bit) != 0 {
			f[bit] = i16(vr, o)
			if bit >= 4 {
				f[bit] = u16(vr, o)
			}
			o += 2
		}
	}
	b.Dx[i] += int32(f[0])
	b.Dy[i] += int32(f[1])
	b.Ax[i] += int32(f[2])
	if c.varOn {
		if f[4] != 0 {
			b.Dx[i] += c.deviceDelta(sub(parent, f[4]))
		}
		if f[5] != 0 {
			b.Dy[i] += c.deviceDelta(sub(parent, f[5]))
		}
		if f[6] != 0 {
			b.Ax[i] += c.deviceDelta(sub(parent, f[6]))
		}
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
		c.applyValue(b.idx, sub(st, 6), st, vf)
	case 2:
		if ci >= u16(st, 6) {
			return false
		}
		c.applyValue(b.idx, sub(st, 8+ci*valueSize(vf)), st, vf)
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
	parent := st // the table device offsets in the value records count from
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
				rec, parent = sub(set, 2+m*size+2), set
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
	c.applyValue(b.idx, rec, parent, vf1)
	c.applyValue(j, sub(rec, s1), parent, vf2)
	if vf2 != 0 {
		j++
	}
	b.idx = j
	return true
}

// anchor reads the Anchor table a of glyph gid (formats 1 to 3). Format 2
// names a contour point of the glyph, used when the plan can look it up and
// the glyph has it; otherwise the table's own coordinates stand. Format 3
// adds the VariationIndex device deltas of its x and y coordinates (see
// deviceDelta for the pixel-size forms).
func (c *ctx) anchor(a []byte, gid uint32) (x, y int, ok bool) {
	if len(a) < 6 {
		return 0, 0, false
	}
	x, y = i16(a, 2), i16(a, 4)
	switch u16(a, 0) {
	case 1:
	case 2:
		if c.points != nil && len(a) >= 8 {
			if px, py, found := c.points(gid, u16(a, 6)); found {
				x, y = int(px), int(py)
			}
		}
	case 3:
		if c.varOn && len(a) >= 10 {
			if o := u16(a, 6); o != 0 {
				x += int(c.deviceDelta(sub(a, o)))
			}
			if o := u16(a, 8); o != 0 {
				y += int(c.deviceDelta(sub(a, o)))
			}
		}
	default:
		return 0, 0, false
	}
	return x, y, true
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
	ex, ey, ok := c.anchor(subAt(st, 6+4*ci), b.ID[i])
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
	xx, xy, ok := c.anchor(subAt(st, 6+4*pi+2), b.ID[j])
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
	c.reverseCursive(child, parent)
	b.Dy[child] = dy
	b.AttachType[child] = AttachCursive
	b.AttachChain[child] = int32(parent - child)
	b.idx = i + 1
	return true
}

// markAnchor returns the anchor and class of mark mi in a MarkArray.
func (c *ctx) markAnchor(ma []byte, mi int, gid uint32) (class, x, y int, ok bool) {
	if mi >= u16(ma, 0) {
		return 0, 0, 0, false
	}
	class = u16(ma, 2+4*mi)
	x, y, ok = c.anchor(subAt(ma, 2+4*mi+2), gid)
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
	class, mx, my, ok := c.markAnchor(subAt(st, 8), mi, b.ID[b.idx])
	if !ok || class >= mcc {
		return false
	}
	ba := subAt(st, 10)
	if bi >= u16(ba, 0) {
		return false
	}
	bx, by, ok := c.anchor(subAt(ba, 2+2*(bi*mcc+class)), b.ID[j])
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
	class, mx, my, ok := c.markAnchor(subAt(st, 8), mi, b.ID[b.idx])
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
	bx, by, ok := c.anchor(subAt(att, 2+2*(comp*mcc+class)), b.ID[j])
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
	class, mx, my, ok := c.markAnchor(subAt(st, 8), mi, b.ID[b.idx])
	if !ok || class >= mcc {
		return false
	}
	m2 := subAt(st, 10)
	if bi >= u16(m2, 0) {
		return false
	}
	bx, by, ok := c.anchor(subAt(m2, 2+2*(bi*mcc+class)), b.ID[j])
	if !ok {
		return false
	}
	c.attachMark(j, bx-mx, by-my)
	return true
}

// reverseCursive prepares glyph child to take a new cursive parent when it
// is already linked to another glyph. The old chain child -> q -> r ... is
// turned around, so the glyphs it joined now hang from child (the vertical
// offset of each link negated) instead of leaving them stranded when child's
// own link is replaced. Walking stops at newParent, the glyph the new link
// goes to. The walk is iterative and bounded.
func (c *ctx) reverseCursive(child, newParent int) {
	b := c.b
	n := b.Len()
	var nodes [maxCursiveChain]int
	var dys, chains [maxCursiveChain]int32
	cnt := 0
	for cur := child; cnt < maxCursiveChain; {
		ch := b.AttachChain[cur]
		if b.AttachType[cur] != AttachCursive || ch == 0 {
			break
		}
		nodes[cnt], dys[cnt], chains[cnt] = cur, b.Dy[cur], ch
		cnt++
		next := cur + int(ch)
		if next == newParent || next < 0 || next >= n {
			break
		}
		cur = next
	}
	for m := range cnt {
		next := nodes[m] + int(chains[m])
		b.AttachType[nodes[m]], b.AttachChain[nodes[m]] = AttachNone, 0
		if next == newParent || next < 0 || next >= n {
			continue
		}
		b.Dy[next] = -dys[m]
		b.AttachType[next], b.AttachChain[next] = AttachCursive, -chains[m]
	}
}

// maxCursiveChain bounds how many glyphs one reversal walks; a longer chain
// is cut, which only a hostile font can build.
const maxCursiveChain = 256
