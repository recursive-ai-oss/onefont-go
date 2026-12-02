package fonttest

import (
	"encoding/binary"
	"math"
)

func f2dot14(v float64) []byte { return u16(int(int16(math.Round(v * 16384)))) }
func fixed16(v float64) []byte { return u32(int(int32(math.Round(v * 65536)))) }

// With returns font with the given tables added or replaced. The font must be
// a plain sfnt, not a collection.
func With(font []byte, tables ...Table) []byte {
	version := binary.BigEndian.Uint32(font)
	n := int(binary.BigEndian.Uint16(font[4:]))
	var out []Table
	for i := range n {
		r := 12 + 16*i
		tag := string(font[r : r+4])
		off := int(binary.BigEndian.Uint32(font[r+8:]))
		ln := int(binary.BigEndian.Uint32(font[r+12:]))
		replaced := false
		for _, t := range tables {
			if t.Tag == tag {
				replaced = true
			}
		}
		if !replaced {
			out = append(out, Table{tag, font[off : off+ln]})
		}
	}
	for _, t := range tables {
		if t.Data != nil {
			out = append(out, t)
		}
	}
	return Assemble(version, out)
}

// AxisDef describes one fvar axis.
type AxisDef struct {
	Tag           string
	Min, Def, Max float64
	NameID        int
}

// InstanceDef is a named instance.
type InstanceDef struct {
	NameID int
	Coords []float64
}

// Fvar builds an fvar table.
func Fvar(axes []AxisDef, instances ...InstanceDef) []byte {
	b := cat(u16(1), u16(0), u16(16), u16(2), u16(len(axes)), u16(20), u16(len(instances)), u16(4+4*len(axes)))
	for _, a := range axes {
		b = cat(b, []byte(a.Tag), fixed16(a.Min), fixed16(a.Def), fixed16(a.Max), u16(0), u16(a.NameID))
	}
	for _, in := range instances {
		b = cat(b, u16(in.NameID), u16(0))
		for _, c := range in.Coords {
			b = cat(b, fixed16(c))
		}
	}
	return b
}

// Avar builds an avar version 1 table; each axis gets its (from, to) pairs.
func Avar(maps ...[][2]float64) []byte {
	b := cat(u16(1), u16(0), u16(0), u16(len(maps)))
	for _, m := range maps {
		b = cat(b, u16(len(m)))
		for _, p := range m {
			b = cat(b, f2dot14(p[0]), f2dot14(p[1]))
		}
	}
	return b
}

// Tuple is one gvar tuple variation.
type Tuple struct {
	Peak       []float64 // ignored when UseShared
	Start, End []float64 // an intermediate region when non-nil
	UseShared  bool
	SharedIdx  int
	Points     []int // nil: all points
	DX, DY     []int // one delta per listed point (or per point)
}

func packPoints(pts []int) []byte {
	var b []byte
	if len(pts) < 128 {
		b = []byte{byte(len(pts))}
	} else {
		b = []byte{0x80 | byte(len(pts)>>8), byte(len(pts))}
	}
	prev := 0
	for i := 0; i < len(pts); {
		run := min(len(pts)-i, 128)
		b = append(b, 0x80|byte(run-1))
		for _, p := range pts[i : i+run] {
			b = cat(b, u16(p-prev))
			prev = p
		}
		i += run
	}
	return b
}

// packDeltas uses the zero, byte and word forms by value class.
func packDeltas(v []int) []byte {
	class := func(x int) int {
		switch {
		case x == 0:
			return 0
		case x >= -128 && x <= 127:
			return 1
		}
		return 2
	}
	var b []byte
	for i := 0; i < len(v); {
		c := class(v[i])
		j := i
		for j < len(v) && j-i < 64 && class(v[j]) == c {
			j++
		}
		run := byte(j - i - 1)
		switch c {
		case 0:
			b = append(b, 0x80|run)
		case 1:
			b = append(b, run)
			for _, x := range v[i:j] {
				b = append(b, byte(int8(x)))
			}
		default:
			b = append(b, 0x40|run)
			for _, x := range v[i:j] {
				b = cat(b, u16(x&0xFFFF))
			}
		}
		i = j
	}
	return b
}

// GvarGlyph is the variation data of one glyph: its tuples and optional
// shared point numbers (which tuples without Points then use).
type GvarGlyph struct {
	Tuples       []Tuple
	SharedPoints []int // non-nil: the tuples that list no points use these
}

// Gvar builds a gvar table with the given shared tuples and per-glyph data.
func Gvar(axisCount int, shared [][]float64, glyphs []GvarGlyph) []byte {
	var sh []byte
	for _, t := range shared {
		for _, v := range t {
			sh = cat(sh, f2dot14(v))
		}
	}
	var data []byte
	offs := []int{0}
	for _, g := range glyphs {
		if len(g.Tuples) > 0 {
			var hdr, ser []byte
			if g.SharedPoints != nil {
				ser = packPoints(g.SharedPoints)
			}
			for _, t := range g.Tuples {
				idx := 0
				var tuple []byte
				if t.UseShared {
					idx = t.SharedIdx
				} else {
					idx |= 0x8000
					for _, v := range t.Peak {
						tuple = cat(tuple, f2dot14(v))
					}
				}
				if t.Start != nil {
					idx |= 0x4000
					for _, v := range t.Start {
						tuple = cat(tuple, f2dot14(v))
					}
					for _, v := range t.End {
						tuple = cat(tuple, f2dot14(v))
					}
				}
				var td []byte
				if t.Points != nil {
					idx |= 0x2000
					td = packPoints(t.Points)
				}
				td = cat(td, packDeltas(t.DX), packDeltas(t.DY))
				hdr = cat(hdr, u16(len(td)), u16(idx), tuple)
				ser = cat(ser, td)
			}
			cnt := len(g.Tuples)
			if g.SharedPoints != nil {
				cnt |= 0x8000
			}
			data = cat(data, u16(cnt), u16(4+len(hdr)), hdr, ser)
			for len(data)%2 != 0 {
				data = append(data, 0)
			}
		}
		offs = append(offs, len(data))
	}
	var offb []byte
	for _, o := range offs {
		offb = cat(offb, u16(o/2))
	}
	hdrLen := 20 + len(offb)
	return cat(u16(1), u16(0), u16(axisCount), u16(len(shared)), u32(hdrLen), u16(len(glyphs)), u16(0),
		u32(hdrLen+len(sh)), offb, sh, data)
}

// Region is one variation region: per axis a start, peak and end.
type Region [][3]float64

// VarSet is one ItemVariationData: its region indexes and delta rows (every
// delta stored as a 16-bit word).
type VarSet struct {
	Regions []int
	Rows    [][]int
}

// VarStore builds an ItemVariationStore.
func VarStore(axisCount int, regions []Region, sets ...VarSet) []byte {
	list := cat(u16(axisCount), u16(len(regions)))
	for _, r := range regions {
		for _, a := range r {
			list = cat(list, f2dot14(a[0]), f2dot14(a[1]), f2dot14(a[2]))
		}
	}
	hdr := 8 + 4*len(sets)
	b := cat(u16(1), u32(hdr), u16(len(sets)))
	body := list
	var setBytes []byte
	for _, s := range sets {
		off := hdr + len(body) + len(setBytes)
		b = cat(b, u32(off))
		d := cat(u16(len(s.Rows)), u16(len(s.Regions)), u16(len(s.Regions)))
		for _, r := range s.Regions {
			d = cat(d, u16(r))
		}
		for _, row := range s.Rows {
			for _, v := range row {
				d = cat(d, u16(v&0xFFFF))
			}
		}
		setBytes = cat(setBytes, d)
	}
	return cat(b, body, setBytes)
}

// IndexMap builds a DeltaSetIndexMap format 0 with 2-byte entries and the
// given number of inner-index bits (1 to 16).
func IndexMap(innerBits int, entries [][2]int) []byte {
	b := cat([]byte{0, byte(1<<4 | (innerBits - 1))}, u16(len(entries)))
	for _, e := range entries {
		b = cat(b, u16(e[0]<<innerBits|e[1]))
	}
	return b
}

// Hvar builds an HVAR table over a variation store and optional maps.
func Hvar(store, advMap, lsbMap []byte) []byte {
	hdr := 20
	off := func(m []byte, at int) ([]byte, int) {
		if m == nil {
			return nil, 0
		}
		return m, at
	}
	_, a := off(advMap, hdr+len(store))
	_, l := off(lsbMap, hdr+len(store)+len(advMap))
	return cat(u16(1), u16(0), u32(hdr), u32(a), u32(l), u32(0), store, advMap, lsbMap)
}

// MvarRecord is one MVAR value record.
type MvarRecord struct {
	Tag          string
	Outer, Inner int
}

// Mvar builds an MVAR table.
func Mvar(store []byte, recs ...MvarRecord) []byte {
	hdr := 12 + 8*len(recs)
	b := cat(u16(1), u16(0), u16(0), u16(8), u16(len(recs)), u16(hdr))
	for _, r := range recs {
		b = cat(b, []byte(r.Tag), u16(r.Outer), u16(r.Inner))
	}
	return cat(b, store)
}

// Variable fixtures: the axis is wght 100 to 900 with default 400.
var wghtAxis = []AxisDef{{"wght", 100, 400, 900, 256}}

var wghtAvar = [][][2]float64{{{-1, -1}, {0, 0}, {0.5, 0.75}, {1, 1}}}

func wghtRegion() []Region { return []Region{{{0, 1, 1}}, {{-1, -1, 0}}} }

// VariableTrueType returns TrueType() with a wght axis, an avar map, gvar
// variations and, when full is set, HVAR and MVAR. Glyph 1 (the square)
// moves with weight: at wght 900 its points 0 and 2 move by (-10,0) and
// (60,100) with the others inferred, and its right phantom point moves by 50.
// At wght 100 every point moves by -20 in x. Glyph 4 (a composite) moves its
// first component by (5,7) at wght 900. With HVAR glyph 1 widens by 100 and
// MVAR changes the ascender by 30 and the x-height by 20 at wght 900.
func VariableTrueType(full bool) []byte {
	// Shared tuple 0 is wght +1. Points 4 to 7 of glyph 1 are its phantom points.
	g1 := GvarGlyph{Tuples: []Tuple{
		{UseShared: true, Points: []int{0, 2, 5}, DX: []int{-10, 60, 50}, DY: []int{0, 100, 0}},
		{Peak: []float64{-1}, DX: []int{-20, -20, -20, -20, -20, -20, -20, -20}, DY: make([]int, 8)},
	}}
	g4 := GvarGlyph{Tuples: []Tuple{
		{UseShared: true, DX: []int{5, 0, 0, 0, 0, 0}, DY: []int{7, 0, 0, 0, 0, 0}},
	}}
	glyphs := make([]GvarGlyph, 7)
	glyphs[1], glyphs[4] = g1, g4
	ts := []Table{
		{"fvar", Fvar(wghtAxis, InstanceDef{257, []float64{700}})},
		{"avar", Avar(wghtAvar...)},
		{"gvar", Gvar(1, [][]float64{{1}}, glyphs)},
		{"HVAR", nil}, {"MVAR", nil},
		{"name", nameTable(append(BaseNames(),
			NameRec{PlatformWindows, 1, 0x409, 256, UTF16("Weight")},
			NameRec{PlatformWindows, 1, 0x409, 257, UTF16("Bold")}))},
	}
	if full {
		rows := make([][]int, 7)
		for i := range rows {
			rows[i] = []int{0}
		}
		rows[1] = []int{100}
		store := VarStore(1, wghtRegion(), VarSet{Regions: []int{0}, Rows: rows})
		mstore := VarStore(1, wghtRegion(), VarSet{Regions: []int{0}, Rows: [][]int{{30}, {20}}})
		ts[3] = Table{"HVAR", Hvar(store, nil, nil)}
		ts[4] = Table{"MVAR", Mvar(mstore, MvarRecord{"hasc", 0, 0}, MvarRecord{"xhgt", 0, 1})}
	}
	return With(TrueType(), ts...)
}
