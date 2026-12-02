package otlayout

// digest is a small set of glyph IDs that may be a superset of the glyphs a
// lookup can start at. Testing it first lets a pass skip most glyphs without
// reading the lookup's tables: for most lookups most glyphs are not covered.
type digest [4]uint64

const digestFull = ^uint64(0)

func (d *digest) add(gid uint32) { d[(gid&255)>>6] |= 1 << (gid & 63) }

func (d *digest) maybe(gid uint32) bool { return d[(gid&255)>>6]>>(gid&63)&1 != 0 }

func (d *digest) setFull() { *d = digest{digestFull, digestFull, digestFull, digestFull} }

// digestWork bounds the glyphs and ranges read while building one digest, so
// a font with enormous coverage tables cannot make plan building slow.
const digestWork = 1 << 14

// addCoverage adds every glyph of a Coverage table, spending from budget.
func (d *digest) addCoverage(cov []byte, budget *int) {
	n := u16(cov, 2)
	switch u16(cov, 0) {
	case 1:
		if 4+2*n > len(cov) {
			n = max(0, (len(cov)-4)/2)
		}
		if *budget -= n; *budget < 0 {
			d.setFull()
			return
		}
		for i := range n {
			d.add(uint32(u16(cov, 4+2*i)))
		}
	case 2:
		if 4+6*n > len(cov) {
			n = max(0, (len(cov)-4)/6)
		}
		for i := range n {
			lo, hi := u16(cov, 4+6*i), u16(cov, 6+6*i)
			if hi < lo {
				continue
			}
			if *budget -= 1 + hi - lo; *budget < 0 || hi-lo >= 255 {
				d.setFull()
				return
			}
			for g := lo; g <= hi; g++ {
				d.add(uint32(g))
			}
		}
	}
}

// firstCoverage returns the Coverage table that decides whether subtable st
// of lookup type typ can apply at a glyph: the glyphs outside it never match.
// It returns nil when the subtable can never apply.
func firstCoverage(typ int, gpos bool, st []byte) []byte {
	context := 5
	chain := 6
	if gpos {
		context, chain = 7, 8
	}
	switch {
	case typ == context && u16(st, 0) == 3:
		return subAt(st, 6)
	case typ == chain && u16(st, 0) == 3:
		return subAt(st, 4+2*u16(st, 2)+2)
	case typ >= 1 && typ <= 8:
		return subAt(st, 2)
	}
	return nil
}

// lookupDigest builds the start-glyph digest of lookup li.
func lookupDigest(t *Table, li int) digest {
	var d digest
	l, ok := t.lookup(li)
	if !ok {
		return d
	}
	budget := digestWork
	for k := range l.nsub {
		typ, st := t.subtable(&l, k)
		if typ == 0 {
			continue
		}
		d.addCoverage(firstCoverage(typ, t.gpos, st), &budget)
	}
	return d
}
