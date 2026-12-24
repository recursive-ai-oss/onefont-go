package otlayout

import (
	"bytes"
	"encoding/binary"
	"reflect"
	"testing"
)

// fuzzInput packs three tables and a glyph run into one byte string:
// three 16-bit lengths, a flag byte, the GSUB, GPOS and GDEF bytes, then
// the glyph IDs (one byte each).
func fuzzInput(gsub, gpos, gdef []byte, flags byte, glyphs []byte) []byte {
	out := binary.BigEndian.AppendUint16(nil, uint16(len(gsub)))
	out = binary.BigEndian.AppendUint16(out, uint16(len(gpos)))
	out = binary.BigEndian.AppendUint16(out, uint16(len(gdef)))
	out = append(out, flags)
	out = append(out, gsub...)
	out = append(out, gpos...)
	out = append(out, gdef...)
	return append(out, glyphs...)
}

// allLookupsPlan runs every lookup (up to a cap) of each table in one stage
// with the global mask, which reaches code a feature selection might not.
func allLookupsPlan(gsub, gpos *Table, gdef *GDEF, noDigest bool) *Plan {
	p := &Plan{gdef: gdef, globalMask: GlobalBit}
	for k, t := range [2]*Table{gsub, gpos} {
		if t == nil {
			continue
		}
		tp := &tablePlan{table: t, stages: make([]planStage, 1)}
		for i := range min(t.LookupCount(), 64) {
			dig, subs := lookupDigests(t, i, &digestBudget{planDigestWork, planSubDigests})
			pl := planLookup{index: i, mask: GlobalBit, autoZWNJ: true, autoZWJ: true, dig: dig, subs: subs}
			if noDigest {
				pl.dig.setFull()
				pl.subs = nil
			}
			tp.stages[0].lookups = append(tp.stages[0].lookups, pl)
		}
		p.tables[k] = tp
	}
	return p
}

// runFuzzCase applies the case in data. spent says a table used up its work
// budget, so that the result is cut short where the budget ran out.
func runFuzzCase(data []byte, noDigest bool) (ids, clusters []uint32, dx []int32, spent, ok bool) {
	if len(data) < 7 {
		return
	}
	n1, n2, n3 := int(data[0])<<8|int(data[1]), int(data[2])<<8|int(data[3]), int(data[4])<<8|int(data[5])
	flags := data[6]
	rest := data[7:]
	if n1+n2+n3 > len(rest) {
		return
	}
	gsubB, gposB, gdefB, glyphs := rest[:n1], rest[n1:n1+n2], rest[n1+n2:n1+n2+n3], rest[n1+n2+n3:]
	if len(glyphs) > 200 {
		glyphs = glyphs[:200]
	}
	gsub, _ := ParseTable(gsubB, false)
	gpos, _ := ParseTable(gposB, true)
	gd := ParseGDEF(gdefB)
	p := allLookupsPlan(gsub, gpos, gd, noDigest)
	switch {
	case flags&0x40 != 0: // a design at the end of the first axis
		p.coords = []int16{full}
	case flags&0x80 != 0: // two axes, one of them negative
		p.coords = []int16{-half, 5000}
	}
	if flags&0xC0 != 0 {
		p.points = func(gid uint32, n int) (int32, int32, bool) { return int32(gid) * 7, int32(n) * 3, n < 8 }
	}
	b := &Buffer{Pool: &Pool{}} // the pool shows what is left of the budgets
	if flags&1 != 0 {
		b.Dir = RTL
	}
	for i, g := range glyphs {
		b.Add('a', uint32(g)%64+uint32(flags>>1&3)*64, uint32(i))
		if flags&0x10 != 0 && i%3 == 1 {
			b.Props[i] |= PropMark
		}
		if flags&0x20 != 0 && i%5 == 4 {
			b.Props[i] |= PropDefaultIgnorable | PropZWNJ
		}
	}
	b.InitGlyphProps(gd)
	b.Pool.AddRun(b.Len())
	b.SetMask(p.GlobalMask())
	p.ApplyGSUB(b)
	b.PreparePositions()
	for i := range b.Ax {
		b.Ax[i] = 100
	}
	p.ApplyGPOS(b)
	n := b.Len()
	if len(b.Cluster) != n || len(b.Mask) != n || len(b.Props) != n || len(b.Cp) != n ||
		len(b.LigID) != n || len(b.LigComp) != n || len(b.Syllable) != n ||
		len(b.Ax) != n || len(b.Dx) != n || len(b.Dy) != n || len(b.AttachType) != n {
		panic("buffer slices out of step")
	}
	if limit := growthLimit(len(glyphs)); n > limit {
		panic("buffer grew past its limit")
	}
	for pass, floored := range b.Pool.floored {
		spent = spent || floored && b.Pool.work[pass] <= 0
	}
	return b.ID, b.Cluster, b.Dx, spent, true
}

// FuzzApply applies the lookups of hostile GSUB, GPOS and GDEF bytes to a
// glyph run: no panic, no runaway growth, and the same answer every time.
// Without the start digest a run does more work for the same answer, so the
// two are compared where neither ran out of budget.
func FuzzApply(f *testing.F) {
	kern := asm([]any{1, ref(0), 0x4, 0, 1, ref(1)}, cov1(1), be(1, 2, -50))
	lig := ligSub(1, []int{9, 2})
	mb := markBase([]int{50}, []int{1}, [2]int{10, 20}, [2]int{100, 200})
	ctxRule := asm([]any{3, 2, 1, ref(0), ref(1), 1, 0}, cov1(1), cov1(2))
	gsub := layoutTable(one("test", 0, 1, 2), []testLookup{
		{1, 0, 0, [][]byte{single1(1, 2)}},
		{4, 8, 0, [][]byte{lig}},
		{5, 0, 0, [][]byte{ctxRule}},
	})
	gpos := layoutTable(one("test", 0, 1), []testLookup{{2, 0, 0, [][]byte{kern}}, {4, 0, 0, [][]byte{mb}}})
	gdef := gdefTable(cls2(1, 2, 1, 50, 52, 3), nil, cov1(51))
	f.Add(fuzzInput(gsub, gpos, gdef, 0, []byte{1, 2, 50, 2, 1, 3, 50}))
	f.Add(fuzzInput(gsub, gpos, gdef, 1|0x10, []byte{1, 2, 50, 51, 1, 2, 50, 51}))
	f.Add(fuzzInput(nil, nil, nil, 0, []byte{1, 2}))
	// Variation seeds: device deltas and anchors of formats 2 and 3 over a
	// GDEF item variation store, and FeatureVariations in the GSUB header.
	vf := asm([]any{1, ref(0), 0x55, 3, 10, ref(1), ref(2)}, cov1(1), varDevice(0, 0), varDevice(0, 1))
	va := asm([]any{3, 100, 200, ref(0), ref(1)}, varDevice(0, 0), varDevice(0, 1))
	vmb := func(anchor []byte) []byte {
		st := asm([]any{1, ref(0), ref(1), 1, ref(2), ref(3)}, cov1(50), cov1(1),
			asm([]any{1, 0, ref(0)}, anchor1(10, 20)), asm([]any{1, ref(0)}, anchor))
		return st
	}
	vgpos := layoutTable(one("test", 0, 1, 2), []testLookup{{1, 0, 0, [][]byte{vf}}, {4, 0, 0, [][]byte{vmb(va)}}, {4, 0, 0, [][]byte{vmb(be(2, 1, 2, 3))}}})
	vgdef := gdefWithStore(cls2(1, 1, 1, 50, 50, 3), 100, -40)
	vgsub := featVarGSUB(fvRecord{conds: [][3]int{{0, half, full}}, hasSubst: true, lookups: []int{1}})
	f.Add(fuzzInput(vgsub, vgpos, vgdef, 0x40, []byte{1, 50, 1, 50, 2}))
	f.Add(fuzzInput(vgsub, vgpos, vgdef, 0x80, []byte{1, 50, 50, 1}))
	f.Fuzz(func(t *testing.T, data []byte) {
		id1, c1, d1, spent1, ok := runFuzzCase(data, false)
		if !ok {
			return
		}
		if id, c, d, _, _ := runFuzzCase(data, false); !reflect.DeepEqual(id1, id) || !reflect.DeepEqual(c1, c) || !reflect.DeepEqual(d1, d) {
			t.Fatal("result differs between runs")
		}
		// Skipping glyphs through the start digest must not change the
		// result compared with trying every glyph.
		id2, c2, d2, spent2, _ := runFuzzCase(data, true)
		if spent1 || spent2 {
			return
		}
		if !reflect.DeepEqual(id1, id2) || !reflect.DeepEqual(c1, c2) || !bytes.Equal(i32bytes(d1), i32bytes(d2)) {
			t.Fatal("result differs with the start digest off")
		}
	})
}

func i32bytes(s []int32) []byte {
	var out []byte
	for _, v := range s {
		out = binary.BigEndian.AppendUint32(out, uint32(v))
	}
	return out
}

// TestMutatedTables corrupts well-formed tables byte by byte, which reaches
// the lookup code far more often than random bytes do.
func TestMutatedTables(t *testing.T) {
	kern := asm([]any{1, ref(0), 0x4, 0, 1, ref(1)}, cov1(1), be(1, 2, -50))
	mb := markBase([]int{50}, []int{1}, [2]int{10, 20}, [2]int{100, 200})
	curs := asm([]any{1, ref(0), 2, 0, ref(1), ref(2), 0}, cov1(1, 2), anchor1(400, 10), anchor1(30, 50))
	ctx := asm([]any{3, 2, 1, ref(0), ref(1), 1, 0}, cov1(1), cov1(2))
	chain := asm([]any{3, 1, ref(0), 2, ref(1), ref(2), 1, ref(3), 1, 1, 0}, cov1(3), cov1(1), cov1(2), cov1(4))
	mult := asm([]any{1, ref(0), 1, ref(1)}, cov1(1), be(2, 1, 1))
	gsub := layoutTable(one("test", 0, 1, 2, 3, 4), []testLookup{
		{1, 0, 0, [][]byte{single1(1, 2)}},
		{4, 8, 0, [][]byte{ligSub(1, []int{9, 2})}},
		{5, 0, 0, [][]byte{ctx}},
		{6, 0x10, 0, [][]byte{chain}},
		{2, 0, 0, [][]byte{mult}},
	})
	gpos := layoutTable(one("test", 0, 1, 2, 3), []testLookup{
		{2, 0, 0, [][]byte{kern}}, {4, 0, 0, [][]byte{mb}}, {3, 0, 0, [][]byte{curs}}, {7, 0, 0, [][]byte{ctx}},
	})
	gdef := gdefTable(cls2(1, 2, 1, 50, 52, 3), cls2(50, 50, 1), cov1(51))
	glyphs := []byte{1, 2, 50, 2, 1, 3, 50, 51, 1, 2}
	seed := fuzzInput(gsub, gpos, gdef, 0x10, glyphs)
	// The same corruption over tables that carry variation data.
	vf := asm([]any{1, ref(0), 0x55, 3, 10, ref(1), ref(2)}, cov1(1), varDevice(0, 0), varDevice(0, 1))
	va := asm([]any{3, 100, 200, ref(0), ref(1)}, varDevice(0, 0), varDevice(0, 1))
	vmb := asm([]any{1, ref(0), ref(1), 1, ref(2), ref(3)}, cov1(50), cov1(1),
		asm([]any{1, 0, ref(0)}, anchor1(10, 20)), asm([]any{1, ref(0)}, va))
	vgpos := layoutTable(one("test", 0, 1), []testLookup{{1, 0, 0, [][]byte{vf}}, {4, 0, 0, [][]byte{vmb}}})
	vgsub := featVarGSUB(fvRecord{conds: [][3]int{{0, half, full}}, hasSubst: true, lookups: []int{1}},
		fvRecord{nullSet: true, hasSubst: true, lookups: []int{0, 1}})
	seeds := [][]byte{seed, fuzzInput(vgsub, vgpos, gdefWithStore(cls2(1, 1, 1, 50, 50, 3), 100, -40), 0x40, []byte{1, 50, 1, 50, 2})}
	rounds := 100000
	if testing.Short() {
		rounds = 5000
	}
	state := uint32(12345)
	next := func() int {
		state = state*1664525 + 1013904223
		return int(state >> 8)
	}
	for range rounds {
		data := bytes.Clone(seeds[next()%len(seeds)])
		for range 1 + next()%4 {
			// Leave the three length fields alone so the tables stay whole.
			i := 7 + next()%(len(data)-7)
			switch next() % 3 {
			case 0:
				data[i] = byte(next())
			case 1:
				data[i] = 0xFF
			default:
				data[i] ^= 1 << (next() % 8)
			}
		}
		id1, c1, d1, spent1, _ := runFuzzCase(data, false)
		id2, c2, d2, spent2, _ := runFuzzCase(data, true)
		if spent1 || spent2 {
			continue
		}
		if !reflect.DeepEqual(id1, id2) || !reflect.DeepEqual(c1, c2) || !bytes.Equal(i32bytes(d1), i32bytes(d2)) {
			t.Fatalf("result differs with the start digest off for %x", data)
		}
	}
}

// FuzzFeatureVariations builds a plan from hostile GSUB bytes (their
// FeatureVariations table in particular) at fuzzed coordinates and applies it.
func FuzzFeatureVariations(f *testing.F) {
	f.Add(featVarGSUB(fvRecord{conds: [][3]int{{0, half, full}}, hasSubst: true, lookups: []int{1}},
		fvRecord{nullSet: true, hasSubst: true, lookups: []int{0}}), int16(full), int16(0))
	f.Add(featVarGSUB(fvRecord{conds: [][3]int{{0, -full, 0}, {1, 0, 5}}, hasSubst: true, lookups: []int{}}), int16(-1), int16(3))
	f.Fuzz(func(t *testing.T, gsub []byte, c0, c1 int16) {
		tbl, err := ParseTable(gsub, false)
		if err != nil {
			return
		}
		run := func() []uint32 {
			pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
			pb.SetCoords([]int16{c0, c1})
			pb.EnableFeature(TagOf("calt"))
			pb.EnableFeature(TagOf("test"))
			p := pb.Build(nil)
			b := &Buffer{}
			for i := range 6 {
				b.Add('a', uint32(i%3)+1, uint32(i))
			}
			b.SetMask(p.GlobalMask())
			b.InitGlyphProps(nil)
			p.ApplyGSUB(b)
			return b.ID
		}
		if a, b := run(), run(); !reflect.DeepEqual(a, b) {
			t.Fatal("not deterministic")
		}
	})
}
