package onefont

// kernSubtable is one horizontal format 0 subtable of the legacy kern table.
type kernSubtable struct {
	pairs    []byte // nPairs records of left u16, right u16, value i16
	override bool   // coverage bit 3: replaces earlier values instead of adding
	minimum  bool   // coverage bit 1: values are minimums, not adjustments
}

// readKern indexes the format 0 subtables of a version 0 kern table
// (OpenType kern). Apple's version 1.0 layout, vertical, cross-stream and
// other formats are skipped.
func (f *Face) readKern() {
	t := f.Table(TagKern)
	if len(t) < 4 || u16(t, 0) != 0 {
		return
	}
	n := u16(t, 2)
	pos := 4
	for range n {
		if !have(t, pos, 6) {
			return
		}
		length, cov := u16(t, pos+2), u16(t, pos+4)
		format := cov >> 8
		horizontal, cross := cov&1 != 0, cov&4 != 0
		if format == 0 && horizontal && !cross && have(t, pos+6, 8) {
			np := min(u16(t, pos+6), (len(t)-pos-14)/6)
			f.kern = append(f.kern, kernSubtable{
				pairs:    t[pos+14 : pos+14+6*np],
				override: cov&8 != 0,
				minimum:  cov&2 != 0,
			})
		}
		// A subtable length of 0 or one that is too short cannot be followed;
		// some fonts with a single large subtable overflow the 16-bit field.
		if length < 6 {
			return
		}
		pos += length
	}
}

// LegacyKern returns the horizontal kerning adjustment in font units between a
// left and right glyph from the legacy kern table only: the sum over format 0
// subtables, where an override subtable replaces what came before. It is 0
// for fonts without a kern table. GPOS kerning is not consulted; [Face.Kerning]
// gives the adjustment the shaper applies, from GPOS or this table.
func (f *Face) LegacyKern(left, right GlyphID) int32 {
	total := 0
	key := int(left)<<16 | int(right)
	for i := range f.kern {
		k := &f.kern[i]
		v, ok := k.find(key)
		switch {
		case !ok:
		case k.minimum:
			if v > total {
				total = v
			}
		case k.override:
			total = v
		default:
			total += v
		}
	}
	return int32(total)
}

func (k *kernSubtable) find(key int) (int, bool) {
	lo, hi := 0, len(k.pairs)/6
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		if u32(k.pairs, 6*m) < key {
			lo = m + 1
		} else {
			hi = m
		}
	}
	if lo < len(k.pairs)/6 && u32(k.pairs, 6*lo) == key {
		return i16(k.pairs, 6*lo+4), true
	}
	return 0, false
}
