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
			pl := planLookup{index: i, mask: GlobalBit, autoZWNJ: true, autoZWJ: true, dig: lookupDigest(t, i)}
			if noDigest {
				pl.dig.setFull()
			}
			tp.stages[0].lookups = append(tp.stages[0].lookups, pl)
		}
		p.tables[k] = tp
	}
	return p
}

func runFuzzCase(data []byte, noDigest bool) (ids, clusters []uint32, dx []int32, ok bool) {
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
	b := &Buffer{}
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
	if limit := max(len(glyphs)*growthFactor, minGrowth); n > limit {
		panic("buffer grew past its limit")
	}
	return b.ID, b.Cluster, b.Dx, true
}

// FuzzApply applies the lookups of hostile GSUB, GPOS and GDEF bytes to a
// glyph run: no panic, no runaway growth, and the same answer every time.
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
	f.Fuzz(func(t *testing.T, data []byte) {
		id1, c1, d1, ok := runFuzzCase(data, false)
		if !ok {
			return
		}
		// Skipping glyphs through the start digest must not change the
		// result compared with trying every glyph.
		id2, c2, d2, _ := runFuzzCase(data, true)
		if !reflect.DeepEqual(id1, id2) || !reflect.DeepEqual(c1, c2) || !bytes.Equal(i32bytes(d1), i32bytes(d2)) {
			t.Fatal("result differs between runs or with the start digest off")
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
		data := bytes.Clone(seed)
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
		id1, c1, d1, _ := runFuzzCase(data, false)
		id2, c2, d2, _ := runFuzzCase(data, true)
		if !reflect.DeepEqual(id1, id2) || !reflect.DeepEqual(c1, c2) || !bytes.Equal(i32bytes(d1), i32bytes(d2)) {
			t.Fatalf("result differs with the start digest off for %x", data)
		}
	}
}
