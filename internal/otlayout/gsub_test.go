package otlayout

import (
	"fmt"
	"reflect"
	"testing"
)

// shapeGSUB builds a plan from hand-made tables, enables every feature, runs
// the substitution pass over ids and returns the buffer.
func shapeGSUB(t testing.TB, gdef []byte, feats []testFeature, lookups []testLookup, ids ...uint32) *Buffer {
	t.Helper()
	tbl, err := ParseTable(layoutTable(feats, lookups), false)
	if err != nil {
		t.Fatal(err)
	}
	pb := NewPlanBuilder(tbl, nil, ParseGDEF(gdef), []Tag{TagOf("DFLT")}, nil)
	for _, f := range feats {
		pb.EnableFeature(TagOf(f.tag))
	}
	p := pb.Build(nil)
	b := &Buffer{}
	for i, id := range ids {
		b.Add(rune('a'+i), id, uint32(i))
	}
	b.SetMask(p.GlobalMask())
	b.InitGlyphProps(ParseGDEF(gdef))
	p.ApplyGSUB(b)
	return b
}

func one(tag string, lookups ...int) []testFeature { return []testFeature{{tag, lookups}} }

func ids(b *Buffer) []uint32      { return append([]uint32(nil), b.ID...) }
func clusters(b *Buffer) []uint32 { return append([]uint32(nil), b.Cluster...) }

func expect(t *testing.T, what string, got, want []uint32) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func single1(delta int, gids ...int) []byte {
	return asm([]any{1, ref(0), delta}, cov1(gids...))
}

func single2(from []int, to []int) []byte {
	w := []any{2, ref(0), len(to)}
	for _, g := range to {
		w = append(w, g)
	}
	return asm(w, cov1(from...))
}

func TestGSUBSingle(t *testing.T) {
	b := shapeGSUB(t, nil, one("test", 0, 1), []testLookup{
		{1, 0, 0, [][]byte{single1(10, 2)}},
		{1, 0, 0, [][]byte{single2([]int{3, 5}, []int{30, 50})}},
	}, 1, 2, 3, 4, 5)
	expect(t, "ids", ids(b), []uint32{1, 12, 30, 4, 50})
	// Delta arithmetic wraps at 16 bits.
	b = shapeGSUB(t, nil, one("test", 0), []testLookup{{1, 0, 0, [][]byte{single1(-5, 3)}}}, 3)
	expect(t, "wrap", ids(b), []uint32{0xFFFE})
}

func TestGSUBMultipleAlternate(t *testing.T) {
	seq := func(gs ...int) []byte { return be(append([]int{len(gs)}, gs...)...) }
	mult := asm([]any{1, ref(0), 3, ref(1), ref(2), ref(3)}, cov1(2, 4, 6), seq(20, 21, 22), seq(), seq(60))
	b := shapeGSUB(t, nil, one("test", 0), []testLookup{{2, 0, 0, [][]byte{mult}}}, 1, 2, 4, 6, 7)
	expect(t, "multiple", ids(b), []uint32{1, 20, 21, 22, 60, 7})
	expect(t, "clusters", clusters(b), []uint32{0, 1, 1, 1, 3, 4})

	alt := asm([]any{1, ref(0), 1, ref(1)}, cov1(5), be(3, 50, 51, 52))
	feats := one("salt", 0)
	tbl, _ := ParseTable(layoutTable(feats, []testLookup{{3, 0, 0, [][]byte{alt}}}), false)
	for _, tc := range []struct {
		value uint32
		want  uint32
	}{{1, 50}, {2, 51}, {3, 52}, {4, 5}, {0, 5}} {
		pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
		p := pb.Build([]Feature{{TagOf("salt"), tc.value}})
		b := &Buffer{}
		b.Add('a', 5, 0)
		b.SetMask(p.GlobalMask())
		p.ApplyGSUB(b)
		if b.ID[0] != tc.want {
			t.Errorf("salt=%d: got %d, want %d", tc.value, b.ID[0], tc.want)
		}
	}
}

func ligSub(first int, ligs ...[]int) []byte {
	// Each lig is {glyph, component...}.
	var blocks [][]byte
	setW := []any{len(ligs)}
	for i, l := range ligs {
		setW = append(setW, ref(i))
		blocks = append(blocks, be(append([]int{l[0], len(l)}, l[1:]...)...))
	}
	set := asm(setW, blocks...)
	return asm([]any{1, ref(0), 1, ref(1)}, cov1(first), set)
}

func TestGSUBLigature(t *testing.T) {
	// f=1 i=2 l=3: ffi-like longest first.
	lk := []testLookup{{4, 0, 0, [][]byte{ligSub(1, []int{9, 2, 3}, []int{8, 2}, []int{7, 1})}}}
	b := shapeGSUB(t, nil, one("liga", 0), lk, 1, 2, 3, 1, 2, 5, 1, 1, 1)
	expect(t, "ids", ids(b), []uint32{9, 8, 5, 7, 1})
	expect(t, "clusters", clusters(b), []uint32{0, 3, 5, 6, 8})
}

func TestGSUBLigatureMarks(t *testing.T) {
	gdef := gdefTable(cls2(1, 3, 1, 50, 52, 3), nil)
	lig := ligSub(1, []int{9, 2})
	// Without IgnoreMarks the mark between the components blocks the ligature.
	b := shapeGSUB(t, gdef, one("liga", 0), []testLookup{{4, 0, 0, [][]byte{lig}}}, 1, 50, 2)
	expect(t, "blocked", ids(b), []uint32{1, 50, 2})
	// With IgnoreMarks the ligature forms and the mark stays after it,
	// attached to the first component, with the ligature's cluster.
	b = shapeGSUB(t, gdef, one("liga", 0), []testLookup{{4, 0x8, 0, [][]byte{lig}}}, 1, 50, 2, 51)
	expect(t, "ids", ids(b), []uint32{9, 50, 51})
	expect(t, "clusters", clusters(b), []uint32{0, 0, 3})
	if b.LigComp[1] != 1 || b.LigID[1] == 0 || b.LigID[1] != b.LigID[0] {
		t.Errorf("mark between components: lig id %d comp %d, ligature id %d", b.LigID[1], b.LigComp[1], b.LigID[0])
	}
	if b.LigID[2] != 0 {
		t.Errorf("mark after ligature has lig id %d; it should stay unattached", b.LigID[2])
	}
	if b.Props[0]&PropLigated == 0 {
		t.Error("ligature glyph not flagged")
	}
}

func TestLookupFlags(t *testing.T) {
	// 1: base, 50-52 marks; mark attachment classes: 50 -> 1, 51 -> 2. Mark
	// set 0 holds 51 only.
	gdef := gdefTable(cls2(1, 3, 1, 50, 52, 3), cls2(50, 50, 1, 51, 51, 2), cov1(51))
	rep := func(flag, set int) []byte {
		b := shapeGSUB(t, gdef, one("test", 0), []testLookup{
			{1, flag, set, [][]byte{single1(100, 1, 2, 50, 51, 52)}},
		}, 1, 2, 50, 51, 52)
		return []byte(fmt.Sprint(ids(b)))
	}
	cases := []struct {
		name      string
		flag, set int
		want      string
	}{
		{"none", 0, 0, "[101 102 150 151 152]"},
		{"ignore bases", 0x2, 0, "[1 2 150 151 152]"},
		{"ignore marks", 0x8, 0, "[101 102 50 51 52]"},
		{"attachment class 2", 0x0200, 0, "[101 102 50 151 52]"},
		{"mark set 0", 0x10, 0, "[101 102 50 151 52]"},
	}
	for _, c := range cases {
		if got := string(rep(c.flag, c.set)); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	// IgnoreLigatures: glyph 2 is a ligature.
	gdef = gdefTable(cls2(1, 1, 1, 2, 2, 2), nil)
	b := shapeGSUB(t, gdef, one("test", 0), []testLookup{{1, 0x4, 0, [][]byte{single1(100, 1, 2)}}}, 1, 2)
	expect(t, "ignore ligatures", ids(b), []uint32{101, 2})
}

func TestGSUBContext(t *testing.T) {
	// Lookup 0 rewrites glyph 2 to 20. Lookup 1 is a context lookup: after
	// 1 comes 2, apply lookup 0 at the second glyph.
	sub0 := testLookup{1, 0, 0, [][]byte{single1(18, 2)}}
	rec := be(1, 0) // sequence index 1, lookup 0

	f1 := asm([]any{1, ref(0), 1, ref(1)}, cov1(1), asm([]any{1, ref(0)}, append(be(2, 1, 2), rec...)))
	f2 := asm([]any{2, ref(0), ref(1), 2, 0, ref(2)},
		cov1(1, 2), cls2(1, 1, 1, 2, 2, 2),
		asm([]any{1, ref(0)}, append(be(2, 1, 2), rec...)))
	f3 := asm([]any{3, 2, 1, ref(0), ref(1), 1, 0}, cov1(1), cov1(2))
	for name, st := range map[string][]byte{"format 1": f1, "format 2": f2, "format 3": f3} {
		b := shapeGSUB(t, nil, one("test", 1), []testLookup{sub0, {5, 0, 0, [][]byte{st}}}, 1, 2, 2, 1, 2)
		expect(t, name, ids(b), []uint32{1, 20, 2, 1, 20})
	}
}

func TestGSUBChain(t *testing.T) {
	sub0 := testLookup{1, 0, 0, [][]byte{single1(18, 2)}}
	rec := be(1, 0)
	// Backtrack 3, input 1 2, lookahead 4; format 3 (coverage tables).
	f3 := asm([]any{3, 1, ref(0), 2, ref(1), ref(2), 1, ref(3), 1, 1, 0},
		cov1(3), cov1(1), cov1(2), cov1(4))
	// The same as format 1.
	rule := append(be(1, 3, 2, 2, 1, 4, 1), rec...)
	f1 := asm([]any{1, ref(0), 1, ref(1)}, cov1(1), asm([]any{1, ref(0)}, rule))
	for name, st := range map[string][]byte{"format 3": f3, "format 1": f1} {
		lk := []testLookup{sub0, {6, 0, 0, [][]byte{st}}}
		b := shapeGSUB(t, nil, one("test", 1), lk, 3, 1, 2, 4, 1, 2, 4, 3, 1, 2)
		expect(t, name, ids(b), []uint32{3, 1, 20, 4, 1, 2, 4, 3, 1, 2})
	}
	// Format 2 with class-based backtrack, input and lookahead.
	cd := cls2(1, 1, 1, 2, 2, 2, 3, 3, 3, 4, 4, 4)
	// Rule: backtrack class 3, input classes 1 2 (given as 2: one after
	// the first), lookahead class 4. The first input glyph is matched by
	// the set index, class 1.
	rule2 := append(be(1, 3, 2, 2, 1, 4, 1), rec...)
	f2 := asm([]any{2, ref(0), ref(1), ref(1), ref(1), 2, 0, ref(2)}, cov1(1), cd, asm([]any{1, ref(0)}, rule2))
	b := shapeGSUB(t, nil, one("test", 1), []testLookup{sub0, {6, 0, 0, [][]byte{f2}}}, 3, 1, 2, 4, 1, 2, 4)
	expect(t, "format 2", ids(b), []uint32{3, 1, 20, 4, 1, 2, 4})
}

func TestGSUBContextLengthChange(t *testing.T) {
	// Lookup 0 splits glyph 2 into 20 21; lookup 1 rewrites glyph 3 through
	// a later record. Records name positions of the run as it then stands:
	// the glyph the first lookup added takes the next index, so the second
	// record reaches it (glyph 21, which lookup 1 leaves alone) and glyph 3
	// is untouched.
	mult := asm([]any{1, ref(0), 1, ref(1)}, cov1(2), be(2, 20, 21))
	l0 := testLookup{2, 0, 0, [][]byte{mult}}
	l1 := testLookup{1, 0, 0, [][]byte{single1(30, 3)}}
	rule := append(be(3, 2, 2, 3), be(1, 0, 2, 1)...)
	ctxSub := asm([]any{1, ref(0), 1, ref(1)}, cov1(1), asm([]any{1, ref(0)}, rule))
	b := shapeGSUB(t, nil, one("test", 2), []testLookup{l0, l1, {5, 0, 0, [][]byte{ctxSub}}}, 0, 1, 2, 3, 4)
	expect(t, "ids", ids(b), []uint32{0, 1, 20, 21, 3, 4})
}

func TestGSUBReverseChain(t *testing.T) {
	// Replace 5 by 50 only when followed by 6 after the substitution of
	// the later glyph: in reverse order 5 5 6 changes only the last 5.
	// Backtrack none, lookahead 6.
	st := asm([]any{1, ref(0), 0, 1, ref(1), 1, 50}, cov1(5), cov1(6))
	b := shapeGSUB(t, nil, one("rclt", 0), []testLookup{{8, 0, 0, [][]byte{st}}}, 5, 5, 6, 5)
	expect(t, "ids", ids(b), []uint32{5, 50, 6, 5})
}

func TestGSUBExtension(t *testing.T) {
	inner := single1(10, 2)
	ext := append(be(1, 1), 0, 0, 0, 8)
	ext = append(ext, inner...)
	b := shapeGSUB(t, nil, one("test", 0), []testLookup{{7, 0, 0, [][]byte{ext}}}, 1, 2)
	expect(t, "ids", ids(b), []uint32{1, 12})
}

func TestGSUBStagesAndOrder(t *testing.T) {
	// Lookup order within a stage follows lookup index, not feature order:
	// lookup 0 (2 -> 3) runs before lookup 1 (3 -> 4) although the feature
	// naming lookup 1 comes first.
	lk := []testLookup{{1, 0, 0, [][]byte{single1(1, 2)}}, {1, 0, 0, [][]byte{single1(1, 3)}}}
	feats := []testFeature{{"aaaa", []int{1}}, {"bbbb", []int{0}}}
	b := shapeGSUB(t, nil, feats, lk, 2)
	expect(t, "same stage", ids(b), []uint32{4})
	// A pause between the features puts lookup 1 in an earlier stage.
	tbl, _ := ParseTable(layoutTable(feats, lk), false)
	pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
	pb.EnableFeature(TagOf("aaaa"))
	paused := 0
	pb.AddPause(GSUB, func(*Buffer) { paused++ })
	pb.EnableFeature(TagOf("bbbb"))
	p := pb.Build(nil)
	buf := &Buffer{}
	buf.Add('a', 2, 0)
	buf.SetMask(p.GlobalMask())
	p.ApplyGSUB(buf)
	expect(t, "two stages", ids(buf), []uint32{3})
	if paused != 1 {
		t.Errorf("pause called %d times", paused)
	}
}

func TestGSUBContextGrowThenIndex(t *testing.T) {
	// Glyphs 1 2 match; the records are (0: 1 -> 1 1) and (1: 2 -> 22). The
	// first record grows the run, and index 1 then names the glyph it added,
	// not the original second glyph.
	dup := asm([]any{1, ref(0), 1, ref(1)}, cov1(1), be(2, 1, 1))
	to22 := single2([]int{2}, []int{22})
	rule := append(be(2, 2, 2), be(0, 0, 1, 1)...)
	ctx := asm([]any{1, ref(0), 1, ref(1)}, cov1(1), asm([]any{1, ref(0)}, rule))
	b := shapeGSUB(t, nil, one("test", 2), []testLookup{{2, 0, 0, [][]byte{dup}}, {1, 0, 0, [][]byte{to22}}, {5, 0, 0, [][]byte{ctx}}}, 1, 2)
	expect(t, "ids", ids(b), []uint32{1, 1, 2})
}

func TestGSUBMarkLigatureMergesSkippedClusters(t *testing.T) {
	// Marks 50 and 51 form a ligature with the base 1 skipped between them
	// (IgnoreBaseGlyphs): the skipped glyph joins the ligature's cluster.
	gdef := gdefTable(cls2(1, 1, 1, 50, 51, 3), nil)
	b := shapeGSUB(t, gdef, one("liga", 0), []testLookup{{4, 0x2, 0, [][]byte{ligSub(50, []int{9, 51})}}}, 50, 1, 51)
	expect(t, "ids", ids(b), []uint32{9, 1})
	expect(t, "clusters", clusters(b), []uint32{0, 0})
}

func TestMarkFilteringSetWithoutGDEF(t *testing.T) {
	// A font with no GDEF has no mark sets: a lookup flagged to use one
	// processes marks as if the flag were clear, so the mark between the
	// components blocks the ligature. Marks come from the properties a
	// shaper set from the characters.
	tbl, _ := ParseTable(layoutTable(one("liga", 0), []testLookup{{4, 0x10, 0, [][]byte{ligSub(1, []int{9, 2})}}}), false)
	pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
	pb.EnableFeature(TagOf("liga"))
	p := pb.Build(nil)
	b := &Buffer{}
	b.Add('a', 1, 0)
	b.Add(0x300, 50, 1)
	b.Add('b', 2, 2)
	b.Props[1] = PropMark
	b.SetMask(p.GlobalMask())
	p.ApplyGSUB(b)
	expect(t, "ids", ids(b), []uint32{1, 50, 2})
}

// Backtrack and lookahead glyphs are not held to the feature's mask: a
// feature a shaper turns on for one glyph still sees the glyphs around it.
func TestGSUBChainContextIgnoresMask(t *testing.T) {
	sub := testLookup{1, 0, 0, [][]byte{single1(18, 1)}}
	// Backtrack 3, input 1, lookahead 4.
	st := asm([]any{3, 1, ref(0), 1, ref(1), 1, ref(2), 1, 0, 0}, cov1(3), cov1(1), cov1(4))
	feats := []testFeature{{"test", []int{1}}}
	tbl, err := ParseTable(layoutTable(feats, []testLookup{sub, {6, 0, 0, [][]byte{st}}}), false)
	if err != nil {
		t.Fatal(err)
	}
	pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
	pb.AddFeature(TagOf("test"), FeaturePerGlyph, 0)
	p := pb.Build(nil)
	mask, _, _ := p.FeatureMask(TagOf("test"))
	b := &Buffer{}
	for i, id := range []uint32{3, 1, 4} {
		b.Add(rune('a'+i), id, uint32(i))
	}
	b.SetMask(p.GlobalMask())
	b.Mask[1] |= mask // only the middle glyph takes part in the feature
	p.ApplyGSUB(b)
	expect(t, "ids", ids(b), []uint32{3, 19, 4})
}
