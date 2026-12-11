package fonttest

import "sort"

// Builders for AAT tables (morx) and their lookup tables.

func binSrch(unitSize, n int) []byte {
	return cat(u16(unitSize), u16(n), u16(0), u16(0), u16(0))
}

// AATLookup0 builds a format 0 lookup: one value per glyph from 0.
func AATLookup0(values []int) []byte {
	b := u16(0)
	for _, v := range values {
		b = cat(b, u16(v))
	}
	return b
}

// AATSegment is a run of glyphs First..Last with one value (format 2) or a
// value per glyph (format 4, Values).
type AATSegment struct {
	First, Last int
	Value       int
	Values      []int
}

// AATLookup2 builds a segment single lookup.
func AATLookup2(segs ...AATSegment) []byte {
	b := cat(u16(2), binSrch(6, len(segs)+1))
	for _, s := range segs {
		b = cat(b, u16(s.Last), u16(s.First), u16(s.Value))
	}
	return cat(b, u16(0xFFFF), u16(0xFFFF), u16(0))
}

// AATLookup4 builds a segment array lookup.
func AATLookup4(segs ...AATSegment) []byte {
	hdr := 2 + 10 + 6*(len(segs)+1)
	b := cat(u16(4), binSrch(6, len(segs)+1))
	var vals []byte
	for _, s := range segs {
		b = cat(b, u16(s.Last), u16(s.First), u16(hdr+len(vals)))
		for _, v := range s.Values {
			vals = cat(vals, u16(v))
		}
	}
	b = cat(b, u16(0xFFFF), u16(0xFFFF), u16(0))
	return cat(b, vals)
}

// AATLookup6 builds a single table lookup from a glyph-to-value map.
func AATLookup6(m map[int]int) []byte {
	var keys []int
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	b := cat(u16(6), binSrch(4, len(keys)+1))
	for _, k := range keys {
		b = cat(b, u16(k), u16(m[k]))
	}
	return cat(b, u16(0xFFFF), u16(0))
}

// AATLookup8 builds a trimmed array lookup.
func AATLookup8(first int, values []int) []byte {
	b := cat(u16(8), u16(first), u16(len(values)))
	for _, v := range values {
		b = cat(b, u16(v))
	}
	return b
}

// AATLookup10 builds an extended trimmed array lookup with values of size bytes.
func AATLookup10(size, first int, values []int) []byte {
	b := cat(u16(10), u16(size), u16(first), u16(len(values)))
	for _, v := range values {
		switch size {
		case 1:
			b = append(b, byte(v))
		case 2:
			b = cat(b, u16(v))
		default:
			b = cat(b, u32(v))
		}
	}
	return b
}

// STX builds the body of a morx state table subtable: the 16-byte header,
// the type-specific header (made by hdr from the offsets of the tails, each
// measured from the start of the body), the class lookup, the state array
// (states[s][class] is an entry index), the entry table (each entry is
// newState, flags and the type's extra words) and the tails.
func STX(nClasses int, class []byte, states [][]int, entries [][]int, tails [][]byte, hdrLen int, hdr func(tailOffs []int) []byte) []byte {
	pos := 16 + hdrLen
	classOff := pos
	pos += len(class)
	pos += pos & 1
	stateOff := pos
	var st []byte
	for _, s := range states {
		for c := 0; c < nClasses; c++ {
			v := 0
			if c < len(s) {
				v = s[c]
			}
			st = cat(st, u16(v))
		}
	}
	pos += len(st)
	entryOff := pos
	var en []byte
	for _, e := range entries {
		for _, w := range e {
			en = cat(en, u16(w&0xFFFF))
		}
	}
	pos += len(en)
	var offs []int
	var tl []byte
	for _, t := range tails {
		offs = append(offs, pos+len(tl))
		tl = cat(tl, t)
	}
	out := cat(u32(nClasses), u32(classOff), u32(stateOff), u32(entryOff))
	if hdr != nil {
		out = cat(out, hdr(offs))
	} else {
		out = cat(out, make([]byte, hdrLen))
	}
	out = cat(out, class)
	for len(out)&1 != 0 {
		out = append(out, 0)
	}
	return cat(out, st, en, tl)
}

// MorxSubtable is one subtable of a morx chain. Kind is the type (0
// rearrangement, 1 contextual, 2 ligature, 4 noncontextual, 5 insertion);
// Coverage holds the flag bits (0x80000000 vertical, 0x40000000 descending).
type MorxSubtable struct {
	Kind     int
	Coverage uint32
	Flags    uint32 // subfeature flags; 0 means 1
	Body     []byte
}

// Morx builds a morx table with one chain whose default flags are
// defaultFlags (0 means 1).
func Morx(defaultFlags uint32, subs ...MorxSubtable) []byte {
	return MorxChains([]uint32{defaultFlags}, [][]MorxSubtable{subs})
}

// MorxChains builds a morx table of several chains.
func MorxChains(flags []uint32, chains [][]MorxSubtable) []byte {
	b := cat(u16(2), u16(0), u32(len(chains)))
	for i, subs := range chains {
		df := flags[i]
		if df == 0 {
			df = 1
		}
		var body []byte
		for _, s := range subs {
			f := s.Flags
			if f == 0 {
				f = 1
			}
			body = cat(body, u32(12+len(s.Body)), u32(int(s.Coverage|uint32(s.Kind))), u32(int(f)), s.Body)
		}
		b = cat(b, u32(int(df)), u32(16+len(body)), u32(0), u32(len(subs)), body)
	}
	return b
}

// Noncontextual builds the body of a type 4 subtable.
func MorxNoncontextual(lookup []byte) []byte { return lookup }

// MorxContextual builds the body of a type 1 subtable; tables are the
// substitution lookups.
func MorxContextual(nClasses int, class []byte, states, entries [][]int, tables ...[]byte) []byte {
	// The substitution array is a list of u32 offsets from its own start,
	// followed by the lookups.
	arr := make([]byte, 0)
	var lk []byte
	base := 4 * len(tables)
	for _, t := range tables {
		arr = cat(arr, u32(base+len(lk)))
		lk = cat(lk, t)
	}
	return STX(nClasses, class, states, entries, [][]byte{cat(arr, lk)}, 4, func(o []int) []byte { return u32(o[0]) })
}

// MorxLigature builds the body of a type 2 subtable from the action list
// (raw 32-bit actions), the component table and the ligature glyph table.
func MorxLigature(nClasses int, class []byte, states, entries [][]int, actions []uint32, components, ligatures []int) []byte {
	var a, c, l []byte
	for _, x := range actions {
		a = cat(a, u32(int(x)))
	}
	for _, x := range components {
		c = cat(c, u16(x))
	}
	for _, x := range ligatures {
		l = cat(l, u16(x))
	}
	return STX(nClasses, class, states, entries, [][]byte{a, c, l}, 12, func(o []int) []byte { return cat(u32(o[0]), u32(o[1]), u32(o[2])) })
}

// MorxInsertion builds the body of a type 5 subtable from the insertion glyph list.
func MorxInsertion(nClasses int, class []byte, states, entries [][]int, glyphs []int) []byte {
	var g []byte
	for _, x := range glyphs {
		g = cat(g, u16(x))
	}
	return STX(nClasses, class, states, entries, [][]byte{g}, 4, func(o []int) []byte { return u32(o[0]) })
}

// MorxRearrangement builds the body of a type 0 subtable.
func MorxRearrangement(nClasses int, class []byte, states, entries [][]int) []byte {
	return STX(nClasses, class, states, entries, nil, 0, nil)
}

// MorxFeature is one entry of a chain's feature table: the registry type
// and selector it answers to and the flags it sets and clears.
type MorxFeature struct {
	Type, Selector uint16
	Enable         uint32
	Disable        uint32 // the complement of the flags the setting turns off
}

// MorxFeatured builds a morx table with one chain that has a feature table.
func MorxFeatured(defaultFlags uint32, features []MorxFeature, subs ...MorxSubtable) []byte {
	b := cat(u16(2), u16(0), u32(1))
	var ft, body []byte
	for _, f := range features {
		ft = cat(ft, u16(int(f.Type)), u16(int(f.Selector)), u32(int(f.Enable)), u32(int(f.Disable)))
	}
	for _, s := range subs {
		f := s.Flags
		if f == 0 {
			f = 1
		}
		body = cat(body, u32(12+len(s.Body)), u32(int(s.Coverage|uint32(s.Kind))), u32(int(f)), s.Body)
	}
	return cat(b, u32(int(defaultFlags)), u32(16+len(ft)+len(body)), u32(len(features)), u32(len(subs)), ft, body)
}

// FeatType is one feature type of a feat table: whether it is exclusive,
// the index of its default setting and the setting selectors.
type FeatType struct {
	Type      uint16
	Exclusive bool
	Default   int // index into Selectors
	Selectors []uint16
}

// Feat builds a version 1 feat table.
func Feat(types ...FeatType) []byte {
	hdr := cat(u32(0x00010000), u16(len(types)), u16(0), u32(0))
	pos := 12 + 12*len(types)
	var names, sets []byte
	for _, t := range types {
		flags := 0x4000 | t.Default
		if t.Exclusive {
			flags |= 0x8000
		}
		names = cat(names, u16(int(t.Type)), u16(len(t.Selectors)), u32(pos+len(sets)), u16(flags), u16(256))
		for _, s := range t.Selectors {
			sets = cat(sets, u16(int(s)), u16(256))
		}
	}
	return cat(hdr, names, sets)
}
