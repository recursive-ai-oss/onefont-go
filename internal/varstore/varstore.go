// Package varstore evaluates OpenType item variation stores and delta-set
// index maps (OpenType "Item variation stores" and "DeltaSetIndexMap"), the
// structures HVAR, MVAR, CFF2, GDEF and GPOS use to say how a value changes
// with the design coordinates.
//
// Coordinates are normalised F2DOT14 values, one per font axis in fvar order,
// as the font's own tables store them. A missing trailing coordinate is 0.
// Every reader checks offsets and counts against the data it was given and
// never panics; a value that cannot be read gives a zero delta.
package varstore

import "errors"

// ErrInvalid reports a store or map whose offsets or counts leave its data.
var ErrInvalid = errors.New("varstore: invalid data")

func u16(b []byte, off int) int {
	if off < 0 || off+2 > len(b) {
		return 0
	}
	return int(b[off])<<8 | int(b[off+1])
}

func i16(b []byte, off int) int { return int(int16(u16(b, off))) }

func u32(b []byte, off int) int {
	if off < 0 || off+4 > len(b) {
		return 0
	}
	return int(uint32(b[off])<<24 | uint32(b[off+1])<<16 | uint32(b[off+2])<<8 | uint32(b[off+3]))
}

func have(b []byte, off, n int) bool {
	return off >= 0 && n >= 0 && off <= len(b) && n <= len(b)-off
}

type dataSet struct {
	items       int
	wordCount   int
	regionCount int
	long        bool
	regions     int // offset of the region index array
	rows        int // offset of the first delta row
	rowSize     int
}

// Store is a parsed ItemVariationStore. It keeps the caller's bytes; it is
// immutable and safe for concurrent use.
type Store struct {
	data        []byte
	axisCount   int
	regionCount int
	regions     int // offset of the first region record
	sets        []dataSet
}

// Parse reads an ItemVariationStore that starts at b[0]. It checks that the
// region list, every data subtable header, every region index and every
// delta row lie inside b.
func Parse(b []byte) (*Store, error) {
	if len(b) < 8 || u16(b, 0) != 1 {
		return nil, ErrInvalid
	}
	listOff, nsets := u32(b, 2), u16(b, 6)
	if !have(b, 8, 4*nsets) || !have(b, listOff, 4) {
		return nil, ErrInvalid
	}
	s := &Store{data: b, axisCount: u16(b, listOff), regionCount: u16(b, listOff+2), regions: listOff + 4}
	if !have(b, s.regions, s.axisCount*s.regionCount*6) {
		return nil, ErrInvalid
	}
	s.sets = make([]dataSet, nsets)
	for i := range nsets {
		off := u32(b, 8+4*i)
		if !have(b, off, 6) {
			return nil, ErrInvalid
		}
		d := dataSet{items: u16(b, off), regionCount: u16(b, off+4)}
		wc := u16(b, off+2)
		d.long = wc&0x8000 != 0
		d.wordCount = wc & 0x7FFF
		if d.wordCount > d.regionCount || !have(b, off+6, 2*d.regionCount) {
			return nil, ErrInvalid
		}
		d.regions = off + 6
		for j := range d.regionCount {
			if u16(b, d.regions+2*j) >= s.regionCount {
				return nil, ErrInvalid
			}
		}
		d.rows = d.regions + 2*d.regionCount
		if d.long {
			d.rowSize = 4*d.wordCount + 2*(d.regionCount-d.wordCount)
		} else {
			d.rowSize = 2*d.wordCount + (d.regionCount - d.wordCount)
		}
		if !have(b, d.rows, d.items*d.rowSize) {
			return nil, ErrInvalid
		}
		s.sets[i] = d
	}
	return s, nil
}

// AxisCount returns the number of axes the region list describes.
func (s *Store) AxisCount() int { return s.axisCount }

// NumSets returns the number of ItemVariationData subtables (outer indices).
func (s *Store) NumSets() int { return len(s.sets) }

// NumRegions returns how many regions the data subtable outer uses, or 0 for
// an outer index the store does not have.
func (s *Store) NumRegions(outer int) int {
	if outer < 0 || outer >= len(s.sets) {
		return 0
	}
	return s.sets[outer].regionCount
}

// NumItems returns how many delta rows subtable outer holds.
func (s *Store) NumItems(outer int) int {
	if outer < 0 || outer >= len(s.sets) {
		return 0
	}
	return s.sets[outer].items
}

// AxisScalar returns how much one axis contributes to a region at normalised
// coordinate c, for a region whose axis runs from start through peak to end
// (all F2DOT14 integers). It follows the item variation store rules: a zero
// peak or an inconsistent triple does not constrain the axis. gvar tuples use
// the same function.
func AxisScalar(c, start, peak, end int) float64 {
	switch {
	case peak == 0, start > peak, peak > end, start < 0 && end > 0:
		return 1
	case c == peak:
		return 1
	case c <= start || c >= end:
		return 0
	case c < peak:
		return float64(c-start) / float64(peak-start)
	}
	return float64(end-c) / float64(end-peak)
}

func coord(coords []int16, a int) int {
	if a < len(coords) {
		return int(coords[a])
	}
	return 0
}

// RegionScalar returns the scalar of region r at coords: the product of its
// axes' contributions. A region index the store lacks gives 0.
func (s *Store) RegionScalar(r int, coords []int16) float64 {
	if r < 0 || r >= s.regionCount {
		return 0
	}
	v := 1.0
	base := s.regions + r*s.axisCount*6
	for a := range s.axisCount {
		p := base + a*6
		v *= AxisScalar(coord(coords, a), i16(s.data, p), i16(s.data, p+2), i16(s.data, p+4))
		if v == 0 {
			return 0
		}
	}
	return v
}

// Scalars appends the scalar of each region of subtable outer to dst, in the
// subtable's region order, and returns the extended slice. An unknown outer
// index appends nothing.
func (s *Store) Scalars(outer int, coords []int16, dst []float64) []float64 {
	if outer < 0 || outer >= len(s.sets) {
		return dst
	}
	d := &s.sets[outer]
	for j := range d.regionCount {
		dst = append(dst, s.RegionScalar(u16(s.data, d.regions+2*j), coords))
	}
	return dst
}

// Delta returns the interpolated delta of row inner in subtable outer at
// coords: each delta times its region's scalar, summed. An outer or inner
// index the store lacks gives 0.
func (s *Store) Delta(outer, inner int, coords []int16) float64 {
	if outer < 0 || outer >= len(s.sets) {
		return 0
	}
	d := &s.sets[outer]
	if inner < 0 || inner >= d.items {
		return 0
	}
	row := d.rows + inner*d.rowSize
	total := 0.0
	pos := row
	for j := range d.regionCount {
		var v int
		switch {
		case d.long && j < d.wordCount:
			v = int(int32(u32(s.data, pos)))
			pos += 4
		case d.long, j < d.wordCount:
			v = i16(s.data, pos)
			pos += 2
		default:
			v = int(int8(s.data[pos]))
			pos++
		}
		if v == 0 {
			continue
		}
		if sc := s.RegionScalar(u16(s.data, d.regions+2*j), coords); sc != 0 {
			total += sc * float64(v)
		}
	}
	return total
}

// IndexMap is a parsed DeltaSetIndexMap. The zero value is an empty map.
type IndexMap struct {
	data      []byte
	count     int
	entrySize int
	innerBits uint
	entries   int
}

// ParseIndexMap reads a DeltaSetIndexMap (format 0 or 1) that starts at b[0].
func ParseIndexMap(b []byte) (IndexMap, error) {
	if len(b) < 4 {
		return IndexMap{}, ErrInvalid
	}
	var m IndexMap
	switch b[0] {
	case 0:
		m.count, m.entries = u16(b, 2), 4
	case 1:
		if len(b) < 6 {
			return IndexMap{}, ErrInvalid
		}
		m.count, m.entries = u32(b, 2), 6
	default:
		return IndexMap{}, ErrInvalid
	}
	f := int(b[1])
	m.entrySize = (f>>4)&3 + 1
	m.innerBits = uint(f&0xF) + 1
	if !have(b, m.entries, m.count*m.entrySize) {
		return IndexMap{}, ErrInvalid
	}
	m.data = b
	return m, nil
}

// Len returns the number of entries.
func (m IndexMap) Len() int { return m.count }

// Lookup returns the (outer, inner) pair for index i. An index past the last
// entry uses the last entry, as the specification says; an empty map gives
// (0, 0).
func (m IndexMap) Lookup(i int) (outer, inner int) {
	if m.count == 0 || i < 0 {
		return 0, 0
	}
	if i >= m.count {
		i = m.count - 1
	}
	p := m.entries + i*m.entrySize
	v := 0
	for k := range m.entrySize {
		v = v<<8 | int(m.data[p+k])
	}
	return v >> m.innerBits, v & (1<<m.innerBits - 1)
}
