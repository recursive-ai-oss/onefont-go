package otlayout

import (
	"encoding/binary"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// gdefWithStore builds a GDEF 1.3 table with the glyph classes given (a
// ClassDef, or nil) and an item variation store of one axis: one region that
// rises from 0 at the default to 1 at the axis maximum, and one row per delta.
func gdefWithStore(classes []byte, deltas ...int) []byte {
	rows := make([][]int, len(deltas))
	for i, d := range deltas {
		rows[i] = []int{d}
	}
	store := fonttest.VarStore(1, []fonttest.Region{{{0, 1, 1}}}, fonttest.VarSet{Regions: []int{0}, Rows: rows})
	hdr := 18
	out := be(1, 3, 0, 0, 0, 0, 0)
	if classes != nil {
		binary.BigEndian.PutUint16(out[4:], uint16(hdr))
	}
	out = binary.BigEndian.AppendUint32(out, uint32(hdr+len(classes)))
	return append(append(out, classes...), store...)
}

// varDevice is a Device table in VariationIndex format.
func varDevice(outer, inner int) []byte { return be(outer, inner, 0x8000) }

const (
	full = 16384
	half = 8192
)

func TestGPOSVariationDeviceValues(t *testing.T) {
	// ValueFormat: x placement 0x1, x advance 0x4, and their devices 0x10, 0x40.
	f1 := asm([]any{1, ref(0), 0x55, 3, 10, ref(1), ref(2)}, cov1(1), varDevice(0, 0), varDevice(0, 1))
	lk := []testLookup{{1, 0, 0, [][]byte{f1}}}
	gdef := gdefWithStore(nil, 100, -40)
	for _, c := range []struct {
		name   string
		coords []int16
		dx, ax int
	}{
		{"default", nil, 3, 510},
		{"zero", []int16{0}, 3, 510},
		{"half", []int16{half}, 53, 510 - 20},
		{"full", []int16{full}, 103, 510 - 40},
		{"no coordinates", []int16{}, 3, 510},
	} {
		b := shapeGPOSAt(t, c.coords, nil, gdef, one("kern", 0), lk, LTR, nil, 1)
		if int(b.Dx[0]) != c.dx || int(b.Ax[0]) != c.ax {
			t.Errorf("%s: dx %d ax %d, want %d %d", c.name, b.Dx[0], b.Ax[0], c.dx, c.ax)
		}
	}
	// Without a GDEF store a variation index has nothing to scale.
	b := shapeGPOSAt(t, []int16{full}, nil, nil, one("kern", 0), lk, LTR, nil, 1)
	if b.Dx[0] != 3 || b.Ax[0] != 510 {
		t.Errorf("no store: dx %d ax %d", b.Dx[0], b.Ax[0])
	}
	// A pixel-size device table (delta format 1) does not change unhinted output.
	f2 := asm([]any{1, ref(0), 0x44, 10, ref(1)}, cov1(1), be(12, 20, 1, 0x1111))
	b = shapeGPOSAt(t, []int16{full}, nil, gdef, one("kern", 0), []testLookup{{1, 0, 0, [][]byte{f2}}}, LTR, nil, 1)
	if b.Ax[0] != 510 {
		t.Errorf("hinting device changed the advance: %d", b.Ax[0])
	}
}

func TestGPOSPairVariationDevice(t *testing.T) {
	// PairPos format 1 whose first value record (x advance 7, with an x
	// advance device) is in a PairSet: the device offset counts from the
	// PairSet, the record's immediate parent, not from the PairPos subtable.
	set := be(1, 2, 7, 0) // count; glyph 2; xAdvance; device offset patched below
	pair := asm([]any{1, ref(0), 0x44, 0, 1, ref(1)}, cov1(1), set)
	setAt := int(binary.BigEndian.Uint16(pair[10:]))
	devAt := len(pair) - setAt // from the PairSet
	pair = append(pair, varDevice(0, 0)...)
	binary.BigEndian.PutUint16(pair[setAt+6:], uint16(devAt))
	b := shapeGPOSAt(t, []int16{full}, nil, gdefWithStore(nil, 100), one("kern", 0),
		[]testLookup{{2, 0, 0, [][]byte{pair}}}, LTR, nil, 1, 2)
	if b.Ax[0] != 500+7+100 {
		t.Errorf("pair advance = %d, want 607", b.Ax[0])
	}
}

func TestGPOSAnchorVariation(t *testing.T) {
	// Mark 50 on base 1, mark anchor (10,20), the base anchor varying.
	markBaseWith := func(baseAnchor []byte) []testLookup {
		markArray := asm([]any{1, 0, ref(0)}, anchor1(10, 20))
		baseArray := asm([]any{1, ref(0)}, baseAnchor)
		st := asm([]any{1, ref(0), ref(1), 1, ref(2), ref(3)}, cov1(50), cov1(1), markArray, baseArray)
		return []testLookup{{4, 0, 0, [][]byte{st}}}
	}
	gdef := gdefWithStore(cls2(1, 1, 1, 50, 50, 3), 100, -40)
	// Format 3: device deltas +100 (x) and -40 (y) at full.
	f3 := asm([]any{3, 100, 200, ref(0), ref(1)}, varDevice(0, 0), varDevice(0, 1))
	for _, c := range []struct {
		coords []int16
		dx, dy int
	}{
		{nil, 100 - 10 - 500, 200 - 20},
		{[]int16{full}, 200 - 10 - 500, 160 - 20},
		{[]int16{half}, 150 - 10 - 500, 180 - 20},
	} {
		b := shapeGPOSAt(t, c.coords, nil, gdef, one("mark", 0), markBaseWith(f3), LTR, nil, 1, 50)
		if int(b.Dx[1]) != c.dx || int(b.Dy[1]) != c.dy {
			t.Errorf("format 3 at %v: dx %d dy %d, want %d %d", c.coords, b.Dx[1], b.Dy[1], c.dx, c.dy)
		}
	}
	// Format 2 names a contour point of the base glyph.
	f2 := be(2, 100, 200, 5)
	pts := func(gid uint32, n int) (int32, int32, bool) {
		if gid == 1 && n == 5 {
			return 300, 400, true
		}
		return 0, 0, false
	}
	b := shapeGPOSAt(t, nil, pts, gdef, one("mark", 0), markBaseWith(f2), LTR, nil, 1, 50)
	if b.Dx[1] != 300-10-500 || b.Dy[1] != 400-20 {
		t.Errorf("format 2 with point: %d %d", b.Dx[1], b.Dy[1])
	}
	// A point the glyph lacks, or no lookup at all, leaves the anchor's own coordinates.
	for _, fn := range []ContourPointFunc{nil, func(uint32, int) (int32, int32, bool) { return 0, 0, false }} {
		b = shapeGPOSAt(t, nil, fn, gdef, one("mark", 0), markBaseWith(f2), LTR, nil, 1, 50)
		if b.Dx[1] != 100-10-500 || b.Dy[1] != 200-20 {
			t.Errorf("format 2 fallback: %d %d", b.Dx[1], b.Dy[1])
		}
	}
}

// fvRecord is one FeatureVariationRecord: ConditionFormat 1 conditions as
// (axis, min, max), and the lookups of the replacement for feature 0.
type fvRecord struct {
	format   int // condition format; 0 means 1
	conds    [][3]int
	nullSet  bool  // the condition set offset is NULL: no conditions
	lookups  []int // replacement lookups; a nil slice means no substitution table
	hasSubst bool
}

// featVarGSUB builds a GSUB 1.1 table: lookup 0 maps glyph 1 to 2, lookup 1
// maps it to 3, and feature 0 ('calt') uses lookup 0. The FeatureVariations
// table holds the records.
func featVarGSUB(records ...fvRecord) []byte {
	old := layoutTable(one("calt", 0), []testLookup{
		{1, 0, 0, [][]byte{single1(1, 1)}},
		{1, 0, 0, [][]byte{single1(2, 1)}},
	})
	// A 1.1 header is 4 bytes longer; the lists move with it.
	g := append([]byte(nil), old[:10]...)
	binary.BigEndian.PutUint16(g[2:], 1)
	for _, at := range []int{4, 6, 8} {
		binary.BigEndian.PutUint16(g[at:], binary.BigEndian.Uint16(g[at:])+4)
	}
	g = append(g, 0, 0, 0, 0)
	g = append(g, old[10:]...)

	fv := be(1, 0)
	fv = binary.BigEndian.AppendUint32(fv, uint32(len(records)))
	hdr := 8 + 8*len(records)
	var body []byte
	for _, r := range records {
		csOff, subOff := 0, 0
		if !r.nullSet {
			csOff = hdr + len(body)
			cs := be(len(r.conds))
			var cb []byte
			for i := range r.conds {
				cs = binary.BigEndian.AppendUint32(cs, uint32(2+4*len(r.conds)+len(cb)))
				cb = append(cb, be(max(r.format, 1), r.conds[i][0], r.conds[i][1], r.conds[i][2])...)
			}
			body = append(append(body, cs...), cb...)
		}
		if r.hasSubst {
			subOff = hdr + len(body)
			s := be(1, 0, 1, 0) // version 1.0, one record: feature 0
			s = binary.BigEndian.AppendUint32(s, 12)
			s = append(s, be(0, len(r.lookups))...)
			body = append(append(body, s...), be(r.lookups...)...)
		}
		fv = binary.BigEndian.AppendUint32(fv, uint32(csOff))
		fv = binary.BigEndian.AppendUint32(fv, uint32(subOff))
	}
	binary.BigEndian.PutUint32(g[10:], uint32(len(g)))
	return append(append(g, fv...), body...)
}

func shapeGSUBTableAt(t *testing.T, gsub []byte, coords []int16, ids ...uint32) []uint32 {
	t.Helper()
	tbl, err := ParseTable(gsub, false)
	if err != nil {
		t.Fatal(err)
	}
	pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
	pb.SetCoords(coords)
	pb.EnableFeature(TagOf("calt"))
	p := pb.Build(nil)
	b := &Buffer{}
	for i, id := range ids {
		b.Add(rune('a'+i), id, uint32(i))
	}
	b.SetMask(p.GlobalMask())
	b.InitGlyphProps(nil)
	p.ApplyGSUB(b)
	return ids2(b)
}

func ids2(b *Buffer) []uint32 { return append([]uint32(nil), b.ID...) }

func TestFeatureVariations(t *testing.T) {
	gsub := featVarGSUB(
		fvRecord{conds: [][3]int{{0, half, full}}, hasSubst: true, lookups: []int{1}}, // heavy: glyph 1 -> 3
		fvRecord{conds: [][3]int{{0, 0, full}}, hasSubst: true, lookups: []int{}},     // any positive: feature empty
		fvRecord{nullSet: true, hasSubst: true, lookups: []int{0, 1}},                 // otherwise: lookup 1 finds glyph 2, which it leaves alone
		fvRecord{conds: [][3]int{{0, -full, full}}, hasSubst: true, lookups: []int{1}},
	)
	for _, c := range []struct {
		name   string
		coords []int16
		want   uint32
	}{
		{"first match wins", []int16{full}, 3},
		{"second record, empty feature", []int16{half / 2}, 1},
		{"at the default the second record holds", nil, 1},
		{"a null condition set holds for everything", []int16{-full}, 2},
	} {
		got := shapeGSUBTableAt(t, gsub, c.coords, 1)
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: glyph %v, want %d", c.name, got, c.want)
		}
	}
	// With no record matching, the font's own feature applies (1 -> 2).
	only := featVarGSUB(fvRecord{conds: [][3]int{{0, half, full}}, hasSubst: true, lookups: []int{1}})
	if got := shapeGSUBTableAt(t, only, []int16{0}, 1); got[0] != 2 {
		t.Errorf("no match: %v", got)
	}
	if got := shapeGSUBTableAt(t, only, []int16{full}, 1); got[0] != 3 {
		t.Errorf("match: %v", got)
	}
	// A condition on an axis the font does not have reads coordinate 0; an
	// unknown condition format never holds; a matching record without a
	// substitution table ends the search with the font's feature unchanged.
	absent := featVarGSUB(fvRecord{conds: [][3]int{{5, 1, full}}, hasSubst: true, lookups: []int{1}})
	if got := shapeGSUBTableAt(t, absent, []int16{full}, 1); got[0] != 2 {
		t.Errorf("absent axis: %v", got)
	}
	noSub := featVarGSUB(fvRecord{conds: [][3]int{{0, 0, full}}}, fvRecord{nullSet: true, hasSubst: true, lookups: []int{1}})
	if got := shapeGSUBTableAt(t, noSub, nil, 1); got[0] != 2 {
		t.Errorf("record without substitution: %v", got)
	}
	unknown := featVarGSUB(fvRecord{format: 2, conds: [][3]int{{0, 0, full}}, hasSubst: true, lookups: []int{1}})
	if got := shapeGSUBTableAt(t, unknown, []int16{full}, 1); got[0] != 2 {
		t.Errorf("unknown condition format: %v", got)
	}
}
