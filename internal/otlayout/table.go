package otlayout

import "errors"

// Table is a parsed GSUB or GPOS header: the script, feature and lookup
// lists, located but not walked. Everything else is read on demand.
type Table struct {
	data     []byte
	scripts  []byte
	features []byte
	lookups  []byte
	gpos     bool
	featVars []byte // FeatureVariations table (header 1.1), or nil
}

// ParseTable reads the header of a GSUB (gpos false) or GPOS (gpos true)
// table. Only the header is validated; lists are bounds-checked when used.
func ParseTable(data []byte, gpos bool) (*Table, error) {
	if len(data) < 10 {
		return nil, errors.New("otlayout: layout table too short")
	}
	if u16(data, 0) != 1 {
		return nil, errors.New("otlayout: unsupported layout table version")
	}
	t := &Table{data: data, gpos: gpos}
	so, fo, lo := u16(data, 4), u16(data, 6), u16(data, 8)
	if so > len(data) || fo > len(data) || lo > len(data) {
		return nil, errors.New("otlayout: layout table list offset out of range")
	}
	t.scripts, t.features, t.lookups = data[so:], data[fo:], data[lo:]
	if u16(data, 2) >= 1 && len(data) >= 14 {
		if o := u32(data, 10); o != 0 && o < len(data) {
			t.featVars = data[o:]
		}
	}
	return t, nil
}

// LookupCount returns the number of lookups in the lookup list.
func (t *Table) LookupCount() int {
	if t == nil {
		return 0
	}
	return u16(t.lookups, 0)
}

// LangSys is a language system: its feature indices and required feature.
type LangSys struct {
	data []byte
}

// findScript returns the Script table for tag.
func (t *Table) findScript(tag Tag) ([]byte, bool) {
	n := u16(t.scripts, 0)
	for i := range n {
		r := 2 + 6*i
		if r+6 > len(t.scripts) {
			break
		}
		if Tag(u32(t.scripts, r)) == tag {
			s := subAt(t.scripts, r+4)
			return s, s != nil
		}
	}
	return nil, false
}

// SelectScript returns the first script among tags that the table has, then
// falls back to DFLT, dflt and latn, the order shaping engines agree on.
// The result is the Script table and the tag that matched.
func (t *Table) SelectScript(tags []Tag) (script []byte, tag Tag, ok bool) {
	for _, tg := range tags {
		if s, ok := t.findScript(tg); ok {
			return s, tg, true
		}
	}
	for _, tg := range [...]Tag{TagOf("DFLT"), TagOf("dflt"), TagOf("latn")} {
		if s, ok := t.findScript(tg); ok {
			return s, tg, true
		}
	}
	return nil, 0, false
}

// SelectLangSys picks the language system for the first of langs the script
// has, else the script's default language system.
func (t *Table) SelectLangSys(script []byte, langs []Tag) (LangSys, bool) {
	n := u16(script, 2)
	for _, lt := range langs {
		for i := range n {
			r := 4 + 6*i
			if r+6 > len(script) {
				break
			}
			if Tag(u32(script, r)) == lt {
				if ls := subAt(script, r+4); ls != nil {
					return LangSys{ls}, true
				}
			}
		}
	}
	if ls := subAt(script, 0); ls != nil {
		return LangSys{ls}, true
	}
	return LangSys{}, false
}

// requiredFeature returns the language system's required feature index.
func (l LangSys) requiredFeature() (int, bool) {
	r := u16(l.data, 2)
	return r, r != 0xFFFF
}

// featureCount is the number of feature indices the language system lists.
func (l LangSys) featureCount() int { return u16(l.data, 4) }

func (l LangSys) featureIndex(i int) int { return u16(l.data, 6+2*i) }

// featureTag returns the tag of feature record fi, ok false when out of range.
func (t *Table) featureTag(fi int) (Tag, bool) {
	if fi >= u16(t.features, 0) || 2+6*fi+6 > len(t.features) {
		return 0, false
	}
	return Tag(u32(t.features, 2+6*fi)), true
}

// feature returns the Feature table of record fi.
func (t *Table) feature(fi int) []byte {
	if fi >= u16(t.features, 0) || 2+6*fi+6 > len(t.features) {
		return nil
	}
	return subAt(t.features, 2+6*fi+4)
}

// findFeature returns the index of the first feature with tag listed by ls.
func (t *Table) findFeature(ls LangSys, tag Tag) (int, bool) {
	for i := range ls.featureCount() {
		fi := ls.featureIndex(i)
		if tg, ok := t.featureTag(fi); ok && tg == tag {
			return fi, true
		}
	}
	return 0, false
}

// lookup is a Lookup table header.
type lookup struct {
	data    []byte
	typ     int
	flag    int
	markSet int
	nsub    int
}

const (
	lookupFlagRTL        = 0x0001
	lookupFlagUseMarkSet = 0x0010
)

func (t *Table) lookup(i int) (lookup, bool) {
	if i < 0 || i >= u16(t.lookups, 0) {
		return lookup{}, false
	}
	d := subAt(t.lookups, 2+2*i)
	if len(d) < 6 {
		return lookup{}, false
	}
	l := lookup{data: d, typ: u16(d, 0), flag: u16(d, 2), nsub: u16(d, 4)}
	if l.flag&lookupFlagUseMarkSet != 0 {
		l.markSet = u16(d, 6+2*l.nsub)
	}
	if 6+2*l.nsub > len(d) {
		l.nsub = (len(d) - 6) / 2
	}
	return l, true
}

// subtable returns subtable k and its lookup type, following an Extension
// subtable (GSUB type 7, GPOS type 9) to the table it wraps. A type of 0
// means the subtable is unusable.
func (t *Table) subtable(l *lookup, k int) (int, []byte) {
	st := subAt(l.data, 6+2*k)
	if st == nil {
		return 0, nil
	}
	ext := 7
	if t.gpos {
		ext = 9
	}
	if l.typ != ext {
		return l.typ, st
	}
	if u16(st, 0) != 1 {
		return 0, nil
	}
	typ := u16(st, 2)
	if typ == ext || typ == 0 {
		return 0, nil
	}
	return typ, sub(st, u32(st, 4))
}

// effectiveType returns the lookup type after following the extension of the
// first subtable.
func (t *Table) effectiveType(l *lookup) int {
	typ, _ := t.subtable(l, 0)
	if typ == 0 {
		return l.typ
	}
	return typ
}
