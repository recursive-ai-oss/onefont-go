package otlayout

import (
	"reflect"
	"testing"
)

func shapeGPOS(t testing.TB, gdef []byte, feats []testFeature, lookups []testLookup, dir Direction, setup func(*Buffer), ids ...uint32) *Buffer {
	t.Helper()
	return shapeGPOSAt(t, nil, nil, gdef, feats, lookups, dir, setup, ids...)
}

// shapeGPOSAt is shapeGPOS at a design position: normalised coordinates and
// the contour point lookup for format 2 anchors.
func shapeGPOSAt(t testing.TB, coords []int16, points ContourPointFunc, gdef []byte, feats []testFeature, lookups []testLookup, dir Direction, setup func(*Buffer), ids ...uint32) *Buffer {
	t.Helper()
	tbl, err := ParseTable(layoutTable(feats, lookups), true)
	if err != nil {
		t.Fatal(err)
	}
	g := ParseGDEF(gdef)
	pb := NewPlanBuilder(nil, tbl, g, []Tag{TagOf("DFLT")}, nil)
	pb.SetCoords(coords)
	pb.SetContourPoints(points)
	for _, f := range feats {
		pb.EnableFeature(TagOf(f.tag))
	}
	p := pb.Build(nil)
	b := &Buffer{Dir: dir}
	for i, id := range ids {
		b.Add(rune('a'+i), id, uint32(i))
	}
	b.SetMask(p.GlobalMask())
	b.InitGlyphProps(g)
	b.PreparePositions()
	for i := range b.Ax {
		b.Ax[i] = 500
	}
	if setup != nil {
		setup(b)
	}
	p.ApplyGPOS(b)
	return b
}

func i32s(s []int32) []int { // for readable failures
	o := make([]int, len(s))
	for i, v := range s {
		o[i] = int(v)
	}
	return o
}

func expectInts(t *testing.T, what string, got []int32, want ...int) {
	t.Helper()
	if !reflect.DeepEqual(i32s(got), want) {
		t.Errorf("%s = %v, want %v", what, i32s(got), want)
	}
}

func anchor1(x, y int) []byte { return be(1, x, y) }

func TestGPOSSingle(t *testing.T) {
	// ValueFormat x placement | x advance.
	f1 := asm([]any{1, ref(0), 0x5, 7, -30}, cov1(2))
	f2 := asm([]any{2, ref(0), 0x4, 2, 11, 22}, cov1(3, 5))
	b := shapeGPOS(t, nil, one("kern", 0, 1), []testLookup{{1, 0, 0, [][]byte{f1}}, {1, 0, 0, [][]byte{f2}}}, LTR, nil, 1, 2, 3, 4, 5)
	expectInts(t, "dx", b.Dx, 0, 7, 0, 0, 0)
	expectInts(t, "ax", b.Ax, 500, 470, 511, 500, 522)
}

func TestGPOSPair(t *testing.T) {
	// Format 1: (1,2) kerns the first glyph by -50; (1,3) moves the second
	// glyph by +4 and the first by -2, so the second is consumed.
	set := be(2, 2, -50, 0, 3, -2, 4)
	f1 := asm([]any{1, ref(0), 0x4, 0x1, 1, ref(1)}, cov1(1), set)
	b := shapeGPOS(t, nil, one("kern", 0), []testLookup{{2, 0, 0, [][]byte{f1}}}, LTR, nil, 1, 2, 1, 3, 2)
	expectInts(t, "ax", b.Ax, 450, 500, 498, 500, 500)
	expectInts(t, "dx", b.Dx, 0, 0, 0, 4, 0)

	// Format 2: classes. Glyph 1 is class 1, glyphs 2..3 are class 1 for the
	// second glyph; the record for (1,1) kerns by -20.
	f2 := asm([]any{2, ref(0), 0x4, 0, ref(1), ref(2), 2, 2, 0, 0, 0, -20}, cov1(1), cls2(1, 1, 1), cls2(2, 3, 1))
	b = shapeGPOS(t, nil, one("kern", 0), []testLookup{{2, 0, 0, [][]byte{f2}}}, LTR, nil, 1, 3, 1, 4)
	expectInts(t, "class ax", b.Ax, 480, 500, 500, 500)
}

func TestGPOSPairSkipsMarks(t *testing.T) {
	gdef := gdefTable(cls2(1, 2, 1, 50, 50, 3), nil)
	set := be(1, 2, -50)
	f1 := asm([]any{1, ref(0), 0x4, 0, 1, ref(1)}, cov1(1), set)
	for _, tc := range []struct {
		flag int
		want int
	}{{0, 500}, {0x8, 450}} {
		b := shapeGPOS(t, gdef, one("kern", 0), []testLookup{{2, tc.flag, 0, [][]byte{f1}}}, LTR, nil, 1, 50, 2)
		if int(b.Ax[0]) != tc.want {
			t.Errorf("flag %#x: first advance %d, want %d", tc.flag, b.Ax[0], tc.want)
		}
	}
}

// markBase builds a MarkBasePos (type 4) subtable: marks in markCov have one
// class with the given anchor; the base glyph has the given anchor.
func markBase(markCov, baseCov []int, mark, base [2]int) []byte {
	w := []any{len(markCov)}
	for range markCov {
		w = append(w, 0, ref(0))
	}
	markArray := asm(w, anchor1(mark[0], mark[1]))
	baseArray := asm([]any{1, ref(0)}, anchor1(base[0], base[1]))
	return asm([]any{1, ref(0), ref(1), 1, ref(2), ref(3)}, cov1(markCov...), cov1(baseCov...), markArray, baseArray)
}

func TestGPOSMarkBase(t *testing.T) {
	gdef := gdefTable(cls2(1, 2, 1, 50, 52, 3), nil)
	lk := []testLookup{{4, 0, 0, [][]byte{markBase([]int{50, 51}, []int{1}, [2]int{10, 20}, [2]int{100, 200})}}}
	ltr := shapeGPOS(t, gdef, one("mark", 0), lk, LTR, nil, 1, 50, 51)
	// Both marks sit on the base: offset by the anchors, minus the advances
	// of the glyphs between the base and the mark.
	expectInts(t, "ltr dx", ltr.Dx, 0, 90-500, 90-500-500)
	expectInts(t, "ltr dy", ltr.Dy, 0, 180, 180)
	rtl := shapeGPOS(t, gdef, one("mark", 0), lk, RTL, nil, 1, 50, 51)
	expectInts(t, "rtl dx", rtl.Dx, 0, 90+500, 90+500+500)
	// A mark with no base before it stays put.
	b := shapeGPOS(t, gdef, one("mark", 0), lk, LTR, nil, 50, 1)
	expectInts(t, "no base", b.Dx, 0, 0)
	// A mark skipped by the lookup's mark filtering set is not attached.
	gdef = gdefTable(cls2(1, 2, 1, 50, 52, 3), nil, cov1(51))
	lk[0].flag, lk[0].markSet = 0x10, 0
	b = shapeGPOS(t, gdef, one("mark", 0), lk, LTR, nil, 1, 50, 51)
	expectInts(t, "filtered dx", b.Dx, 0, 0, 90-500-500)
}

func TestGPOSMarkMark(t *testing.T) {
	gdef := gdefTable(cls2(1, 2, 1, 50, 52, 3), nil)
	// Mark 52 attaches to mark 51 (Mark2) with anchors (5,5) and (50,60).
	markArray := asm([]any{1, 0, ref(0)}, anchor1(5, 5))
	mark2 := asm([]any{1, ref(0)}, anchor1(50, 60))
	st := asm([]any{1, ref(0), ref(1), 1, ref(2), ref(3)}, cov1(52), cov1(51), markArray, mark2)
	b := shapeGPOS(t, gdef, one("mkmk", 0), []testLookup{{6, 0, 0, [][]byte{st}}}, LTR, nil, 1, 51, 52)
	expectInts(t, "dx", b.Dx, 0, 0, 45-500)
	expectInts(t, "dy", b.Dy, 0, 0, 55)
	if b.AttachChain[2] != -1 {
		t.Errorf("chain = %d", b.AttachChain[2])
	}
	// Marks that belong to different ligature components do not attach.
	b = shapeGPOS(t, gdef, one("mkmk", 0), []testLookup{{6, 0, 0, [][]byte{st}}}, LTR, func(b *Buffer) {
		b.LigID[1], b.LigComp[1] = 3, 1
		b.LigID[2], b.LigComp[2] = 3, 2
	}, 1, 51, 52)
	expectInts(t, "other component", b.Dx, 0, 0, 0)
}

func TestGPOSMarkLig(t *testing.T) {
	gdef := gdefTable(cls2(1, 1, 1, 9, 9, 2, 50, 50, 3), nil)
	// Ligature 9 has two components with anchors (100,0) and (300,0); the
	// mark anchor is (0,0).
	markArray := asm([]any{1, 0, ref(0)}, anchor1(0, 0))
	att := asm([]any{2, ref(0), ref(1)}, anchor1(100, 0), anchor1(300, 0))
	ligArray := asm([]any{1, ref(0)}, att)
	st := asm([]any{1, ref(0), ref(1), 1, ref(2), ref(3)}, cov1(50), cov1(9), markArray, ligArray)
	lk := []testLookup{{5, 0, 0, [][]byte{st}}}
	set := func(id uint16, comp uint8) func(*Buffer) {
		return func(b *Buffer) {
			b.Props[0] |= PropLigated
			b.LigID[0], b.LigComp[0] = 1, 2
			b.LigID[1], b.LigComp[1] = id, comp
		}
	}
	b := shapeGPOS(t, gdef, one("mark", 0), lk, LTR, set(1, 1), 9, 50)
	expectInts(t, "first component", b.Dx, 0, 100-500)
	b = shapeGPOS(t, gdef, one("mark", 0), lk, LTR, set(1, 2), 9, 50)
	expectInts(t, "second component", b.Dx, 0, 300-500)
	b = shapeGPOS(t, gdef, one("mark", 0), lk, LTR, set(0, 0), 9, 50)
	expectInts(t, "unattached mark goes to the last component", b.Dx, 0, 300-500)
}

func TestGPOSCursive(t *testing.T) {
	// Glyph 1 has only an exit anchor (400,10); glyph 2 only an entry
	// anchor (30,50).
	st := asm([]any{1, ref(0), 2, 0, ref(1), ref(2), 0}, cov1(1, 2), anchor1(400, 10), anchor1(30, 50))
	lk := []testLookup{{3, 0, 0, [][]byte{st}}}
	b := shapeGPOS(t, nil, one("curs", 0), lk, LTR, nil, 1, 2)
	expectInts(t, "ltr ax", b.Ax, 400, 470)
	expectInts(t, "ltr dx", b.Dx, 0, -30)
	expectInts(t, "ltr dy", b.Dy, 0, 10-50)
	b = shapeGPOS(t, nil, one("curs", 0), lk, RTL, nil, 1, 2)
	expectInts(t, "rtl ax", b.Ax, 500-400, 30)
	expectInts(t, "rtl dx", b.Dx, -400, 0)
	// The RightToLeft lookup flag makes the earlier glyph the child, which
	// moves it instead.
	lk[0].flag = 1
	b = shapeGPOS(t, nil, one("curs", 0), lk, LTR, nil, 1, 2)
	expectInts(t, "flag dy", b.Dy, 50-10, 0)
	// Three glyphs chain: the middle one follows the first, the last the middle.
	st = asm([]any{1, ref(0), 3, 0, ref(1), ref(2), ref(1), ref(2), 0}, cov1(1, 2, 3), anchor1(400, 10), anchor1(0, 50))
	b = shapeGPOS(t, nil, one("curs", 0), []testLookup{{3, 0, 0, [][]byte{st}}}, LTR, nil, 1, 2, 3)
	expectInts(t, "chain dy", b.Dy, 0, 10-50, 2*(10-50))
}

func TestGPOSCursiveReverse(t *testing.T) {
	// Lookup 0 joins glyph 2 to glyph 1 (2 is the child). Lookup 1, with the
	// RightToLeft flag, makes glyph 2 the child of glyph 3. Glyph 2 then has
	// two links: the older chain 2 -> 1 is turned around so that glyph 1 hangs
	// from glyph 2, and its vertical offset is the sum along the chain. The
	// expected numbers are HarfBuzz's output for the same font.
	c0 := asm([]any{1, ref(0), 2, 0, ref(1), ref(2), 0}, cov1(1, 2), anchor1(400, 10), anchor1(0, 50))
	c1 := asm([]any{1, ref(0), 2, 0, ref(1), ref(2), 0}, cov1(2, 3), anchor1(400, 30), anchor1(0, 70))
	lk := []testLookup{{3, 0, 0, [][]byte{c0}}, {3, 1, 0, [][]byte{c1}}}
	b := shapeGPOS(t, nil, one("curs", 0, 1), lk, LTR, nil, 1, 2, 3)
	expectInts(t, "dy", b.Dy, 80, 40, 0)
	expectInts(t, "ax", b.Ax, 400, 400, 500)
	// Without the first lookup there is nothing to reverse.
	b = shapeGPOS(t, nil, one("curs", 1), lk, LTR, nil, 1, 2, 3)
	expectInts(t, "second lookup alone dy", b.Dy, 0, 40, 0)
}

func TestGPOSContext(t *testing.T) {
	// Lookup 0 adds 7 to the advance. The context lookup runs it on the
	// second glyph of the sequence 1 2.
	l0 := testLookup{1, 0, 0, [][]byte{asm([]any{1, ref(0), 0x4, 7}, cov1(1, 2))}}
	f3 := asm([]any{3, 2, 1, ref(0), ref(1), 1, 0}, cov1(1), cov1(2))
	b := shapeGPOS(t, nil, one("kern", 1), []testLookup{l0, {7, 0, 0, [][]byte{f3}}}, LTR, nil, 1, 2, 2, 1, 2)
	expectInts(t, "ax", b.Ax, 500, 507, 500, 500, 507)
}

func TestResolveAttachmentsCycle(t *testing.T) {
	b := &Buffer{}
	for i := range 4 {
		b.Add('a', uint32(i), uint32(i))
	}
	b.PreparePositions()
	// 0 -> 1 -> 2 -> 0 is a cycle; 3 hangs from 2.
	b.AttachType = []uint8{AttachMark, AttachMark, AttachMark, AttachMark}
	b.AttachChain = []int32{1, 1, -2, -1}
	b.Dx = []int32{1, 1, 1, 1}
	b.ResolveAttachments() // must finish
	if b.AttachType[2] != AttachNone && b.AttachType[0] != AttachNone && b.AttachType[1] != AttachNone {
		t.Error("cycle was not broken")
	}
	// Links that leave the buffer are dropped.
	b.AttachType = []uint8{AttachMark, 0, 0, 0}
	b.AttachChain = []int32{-5, 0, 0, 0}
	b.ResolveAttachments()
	if b.AttachType[0] != AttachNone {
		t.Error("out-of-range link kept")
	}
}

func TestZeroMarksLateBeforeAttach(t *testing.T) {
	// Two marks on one base. With the marks' advances zeroed before
	// attachments are resolved, both land on the base; with them left in, the
	// second mark is also moved back over the first mark's advance.
	gdef := gdefTable(cls2(1, 2, 1, 50, 52, 3), nil)
	mb := markBase([]int{50, 51}, []int{1}, [2]int{10, 20}, [2]int{100, 200})
	tbl, err := ParseTable(layoutTable(one("mark", 0), []testLookup{{4, 0, 0, [][]byte{mb}}}), true)
	if err != nil {
		t.Fatal(err)
	}
	run := func(z ZeroMarks) []int32 {
		g := ParseGDEF(gdef)
		pb := NewPlanBuilder(nil, tbl, g, []Tag{TagOf("DFLT")}, nil)
		pb.SetZeroMarkAdvances(z)
		pb.EnableFeature(TagOf("mark"))
		p := pb.Build(nil)
		b := &Buffer{}
		for i, id := range []uint32{1, 50, 51} {
			b.Add(rune('a'+i), id, uint32(i))
		}
		b.SetMask(p.GlobalMask())
		b.InitGlyphProps(g)
		b.PreparePositions()
		for i := range b.Ax {
			b.Ax[i] = 500
		}
		p.ApplyGPOS(b)
		return b.Dx
	}
	expectInts(t, "late", run(ZeroMarksLate), 0, 90-500, 90-500)
	expectInts(t, "none", run(ZeroMarksNone), 0, 90-500, 90-500-500)
}
