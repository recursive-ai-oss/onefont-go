package onefont

// Small fonts and texts that would cost seconds or gigabytes if a part of the
// font were read again each time something points at it. Each test bounds the
// work or the allocation, never the time.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"runtime"
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/complexshape"
	ft "recursiveai.org/go/onefont/internal/fonttest"
)

func allocatedMB(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return (b.TotalAlloc - a.TotalAlloc) >> 20
}

func words(v ...int) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint16(b, uint16(x))
	}
	return b
}

func bytesOf(p ...[]byte) []byte { return bytes.Join(p, nil) }

// gvarFont has glyph 1 ('A') with the given points and tuples over them, and
// an HVAR too short to use, so advances come from gvar.
func gvarFont(points, tuples int) []byte {
	pts := make([]ft.GlyphPoint, points)
	for i := range pts {
		pts[i] = ft.GlyphPoint{On: true}
	}
	g := ft.SimpleGlyph([]int{points - 1}, pts, nil)
	dx := make([]int, points+4)
	dx[points+1] = 2 // the advance phantom point
	var ts []ft.Tuple
	for range tuples {
		ts = append(ts, ft.Tuple{Peak: []float64{1}, DX: dx, DY: make([]int, points+4)})
	}
	cmap := words(4, 32, 0, 4, 4, 1, 0, 0x41, 0xFFFF, 0, 0x41, 0xFFFF, 0xFFC0, 1, 0, 0)
	return ft.With(ft.Custom([][]byte{nil, g}, ft.CmapSub{Plat: 3, Enc: 1, Data: cmap}),
		ft.Table{Tag: "fvar", Data: ft.Fvar([]ft.AxisDef{{Tag: "wght", Min: 100, Def: 400, Max: 900, NameID: 256}})},
		ft.Table{Tag: "gvar", Data: ft.Gvar(1, nil, []ft.GvarGlyph{{}, {Tuples: ts}})})
}

func bold(t *testing.T, data []byte) *Instance {
	t.Helper()
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	in, err := f.Instance(Variation{Tag: MakeTag("wght"), Value: 900})
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestGlyphProgramsRunOncePerGlyph(t *testing.T) {
	in := bold(t, gvarFont(2000, 8))
	run, err := Shape(strings.Repeat("A", 200), in)
	if err != nil {
		t.Fatal(err)
	}
	base := in.face.Advance(1)
	if got := run.AdvanceX[199]; got != base+16 {
		t.Fatalf("advance %d, want %d", got, base+16)
	}
	// 8 tuples of 2004 points, for one glyph.
	if got := in.cache.Load().spent.Load(); got != 8*2004 {
		t.Errorf("spent %d, want the cost of one glyph", got)
	}
	// Past the budget a glyph keeps the advance of the default design.
	over := bold(t, gvarFont(2000, 8))
	glyphCacheOf(&over.cache).spent.Store(maxGlyphWork)
	if got := over.Advance(1); got != base {
		t.Errorf("over budget: advance %d, want %d", got, base)
	}
}

func TestMarkBoxesRunOncePerGlyph(t *testing.T) {
	// Glyph 1 draws through subroutines; with no GPOS the marks' boxes are read.
	subs := [][]byte{append(ft.CharString(1, 0, ft.OpRmoveto), ft.OpReturn...)}
	call := ft.CharString(-107, ft.OpCallsubr, ft.OpEndchar)
	data := ft.CustomCFF([][]byte{call, call, call, call}, nil, subs)
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Shape("A"+strings.Repeat("\u0301", 500), f); err != nil {
		t.Fatal(err)
	}
	if got := f.boxes.Load().spent.Load(); got == 0 || got > 40 {
		t.Errorf("spent %d operators, want those of two glyphs", got)
	}
}

func TestCompositeSharesOneVariationBudget(t *testing.T) {
	// Glyph 2 places glyph 1, of 5000 points and 200 tuples, 50 times: each
	// placing is within the limit, and the outline as a whole is not.
	var comp []byte
	for i := range 50 {
		flags := 0x0022 // XY arguments, more components
		if i == 49 {
			flags = 0x0002
		}
		comp = append(comp, words(flags, 1, 0)...)
	}
	glyph2 := bytesOf(words(0xFFFF, 0, 0, 0, 0), comp)
	pts := make([]ft.GlyphPoint, 5000)
	simple := ft.SimpleGlyph([]int{4999}, pts, nil)
	dz := make([]int, 5004)
	ts := make([]ft.Tuple, 200)
	for i := range ts {
		ts[i] = ft.Tuple{Peak: []float64{1}, DX: dz, DY: dz}
	}
	data := ft.With(ft.Custom([][]byte{nil, simple, glyph2}, ft.CmapSub{Plat: 3, Enc: 1, Data: words(4, 24, 0, 2, 2, 0, 0, 0xFFFF, 0, 0xFFFF, 1, 0)}),
		ft.Table{Tag: "fvar", Data: ft.Fvar([]ft.AxisDef{{Tag: "wght", Min: 100, Def: 400, Max: 900, NameID: 256}})},
		ft.Table{Tag: "gvar", Data: ft.Gvar(1, nil, []ft.GvarGlyph{{}, {Tuples: ts}, {}})})
	in := bold(t, data)
	if _, err := in.GlyphPath(2); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("50 components of 5000 varied points: %v, want the work limit", err)
	}
}

func TestVsindexCountsItsRegions(t *testing.T) {
	// Selecting a subtable works out its region scalars, so it costs more than
	// one operator: here 200,000 operators and 100,000 regions.
	var sub []byte
	for range 10000 {
		sub = append(sub, ft.CharString(1, ft.OpVsindex)...)
	}
	sub = append(sub, ft.OpReturn...)
	var cs []byte
	for range 10 {
		cs = append(cs, ft.CharString(-107, ft.OpCallsubr)...)
	}
	f, err := Parse(ft.CustomCFF2([][]byte{nil, cs}, nil, [][]byte{sub}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.GlyphPath(1); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("%v, want the work limit", err)
	}
}

// nameFont has records name records that all point into one string of size
// bytes, the i-th starting shift*i bytes in.
func nameFont(records, size, shift int) []byte {
	name := words(0, records, 6+12*records)
	for i := range records {
		name = append(name, words(3, 1, 0x409, 256, size-shift*records, shift*i)...)
	}
	name = append(name, make([]byte, size)...)
	return ft.With(ft.TrueType(), ft.Table{Tag: "name", Data: name})
}

func TestNameStringsDecodedOnce(t *testing.T) {
	for _, shift := range []int{0, 2} {
		f, err := Parse(nameFont(2000, 60000, shift))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		if mb := allocatedMB(func() {
			for range f.NameRecords() {
				n++
			}
		}); mb > 20 {
			t.Errorf("shift %d: %d MB for 2000 records of one string", shift, mb)
		}
		if shift == 0 && n != 2000 || n == 0 {
			t.Errorf("shift %d: %d records", shift, n)
		}
	}
}

func TestNamedInstancesReadNamesOnce(t *testing.T) {
	inst := make([]ft.InstanceDef, 2000)
	for i := range inst {
		inst[i] = ft.InstanceDef{NameID: 256, Coords: []float64{400}}
	}
	data := ft.With(nameFont(1, 60000, 0),
		ft.Table{Tag: "fvar", Data: ft.Fvar([]ft.AxisDef{{Tag: "wght", Min: 100, Def: 400, Max: 900, NameID: 256}}, inst...)})
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var got []NamedInstance
	if mb := allocatedMB(func() { got = f.NamedInstances() }); mb > 20 {
		t.Errorf("%d MB for 2000 instances of one name", mb)
	}
	if len(got) != 2000 || len(got[1999].Name) != 30000 {
		t.Errorf("%d instances", len(got))
	}
}

func TestColorWalkBoundsVariationRegions(t *testing.T) {
	// A store of 4000 regions, and layers of variable solids that each read it.
	regions := make([]ft.Region, 4000)
	for i := range regions {
		regions[i] = ft.Region{{0, 1, 1}}
	}
	idx := make([]int, len(regions))
	for i := range idx {
		idx[i] = i
	}
	store := ft.VarStore(1, regions, ft.VarSet{Regions: idx, Rows: [][]int{make([]int, len(regions))}})
	layers := make([]*ft.Paint, 250)
	for i := range layers {
		layers[i] = ft.NewPaint(3, ft.B16(0), ft.B16(0x4000), ft.B32(0))
	}
	root := ft.NewPaint(1, ft.B8(250), ft.B32(0))
	data := ft.With(ft.TrueType(),
		ft.Table{Tag: "fvar", Data: ft.Fvar([]ft.AxisDef{{Tag: "wght", Min: 100, Def: 400, Max: 900, NameID: 256}})},
		ft.Table{Tag: "COLR", Data: ft.COLR(ft.COLRSpec{V1: []ft.BasePaint{{Glyph: 1, Paint: root}}, Layers: layers, Store: store})})
	in := bold(t, data)
	c := in.Colors()
	ref, ok := c.Root(1)
	if !ok {
		t.Fatal("no paint")
	}
	// The same graph of the same glyph, walked many times in a row, is allowed
	// every time: the budget belongs to one walk.
	small := 0
	err := c.Walk(ref, func(int, Paint) bool { small++; return true })
	if err != nil || small != 251 {
		t.Fatalf("250 layers: %d nodes, %v", small, err)
	}
	// Nested layer lists make 60,000 nodes of them.
	for range 250 {
		layers = append(layers, ft.NewPaint(1, ft.B8(250), ft.B32(0)))
	}
	root = ft.NewPaint(1, ft.B8(250), ft.B32(250))
	data = ft.With(ft.TrueType(),
		ft.Table{Tag: "fvar", Data: ft.Fvar([]ft.AxisDef{{Tag: "wght", Min: 100, Def: 400, Max: 900, NameID: 256}})},
		ft.Table{Tag: "COLR", Data: ft.COLR(ft.COLRSpec{V1: []ft.BasePaint{{Glyph: 1, Paint: root}}, Layers: layers, Store: store})})
	c = bold(t, data).Colors()
	ref, _ = c.Root(1)
	nodes := 0
	err = c.Walk(ref, func(int, Paint) bool { nodes++; return true })
	if !errors.Is(err, ErrLimit) || nodes > 2*maxWalkWork/4000 {
		t.Errorf("%d nodes, %v: want the walk to stop", nodes, err)
	}
}

func TestMorxRearrangementOfLongRange(t *testing.T) {
	// A marks the first glyph, and every B after it marks the last and
	// exchanges the two ends of the whole range.
	class := ft.AATLookup8(1, []int{4, 5})
	body := ft.MorxRearrangement(6, class,
		[][]int{{0, 0, 0, 0, 1, 0}, {0, 0, 0, 0, 0, 2}},
		[][]int{{0, 0}, {1, 0x8000}, {1, 0x2001}})
	f, err := Parse(ft.With(ft.TrueType(), ft.Table{Tag: "morx", Data: ft.Morx(1, ft.MorxSubtable{Kind: 0, Body: body})}))
	if err != nil {
		t.Fatal(err)
	}
	text := "A" + strings.Repeat("B", 6000)
	if mb := allocatedMB(func() {
		if _, err := Shape(text, f); err != nil {
			t.Fatal(err)
		}
	}); mb > 40 {
		t.Errorf("%d MB: every step moved the whole range", mb)
	}
}

// layoutTable is a GSUB with one feature, ccmp, listing the lookups refs
// picks; all n lookups are the one given.
func sharedLayoutTable(n int, refs []int, lookup []byte) []byte {
	script := bytesOf(words(4, 0), words(0, 0xFFFF, 1, 0))
	scripts := bytesOf(words(1), []byte("DFLT"), words(8), script)
	feat := words(0, len(refs))
	for _, r := range refs {
		feat = append(feat, words(r)...)
	}
	feats := bytesOf(words(1), []byte("ccmp"), words(8), feat)
	list := words(n)
	for range n {
		list = append(list, words(2+2*n)...)
	}
	list = append(list, lookup...)
	return bytesOf(words(1, 0, 10, 10+len(scripts), 10+len(scripts)+len(feats)), scripts, feats, list)
}

func TestPlanOfSharedSubtables(t *testing.T) {
	// 300 lookups at one lookup table of 30000 subtables, all the same.
	const subs = 30000
	lk := words(1, 0, subs)
	for range subs {
		lk = append(lk, words(6+2*subs)...)
	}
	lk = append(lk, words(1, 6, 1, 1, 1, 900)...)
	refs := make([]int, 300)
	for i := range refs {
		refs[i] = i
	}
	f, err := Parse(ft.With(ft.TrueType(), ft.Table{Tag: "GSUB", Data: sharedLayoutTable(300, refs, lk)}))
	if err != nil {
		t.Fatal(err)
	}
	if mb := allocatedMB(func() {
		if _, err := Shape("ABAB", f); err != nil {
			t.Fatal(err)
		}
	}); mb > 40 {
		t.Errorf("%d MB to plan 300 lookups", mb)
	}
}

func TestPlansSurviveScriptAlternation(t *testing.T) {
	f, err := Parse(ft.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	text := []string{"a", "\u03B1", "\u0431", "\u0561", "\u05D0", "\u0627", "\u0915", "\u0995", "\u0E01", "\u10D0", "\u1200", "\u13A0"}
	s := NewShaper()
	s.noFast = true
	var run Run
	for range 3 {
		for _, x := range text {
			if err := s.Shape(&run, x, f); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(s.plans) != len(text) {
		t.Errorf("%d plans for %d scripts", len(s.plans), len(text))
	}
}

func TestWOFFTablesShareOneInflater(t *testing.T) {
	// 64 zero bytes as a zlib stream. It is fixed here because what a Writer makes
	// of so little differs between Go versions, and a table must not grow.
	const z = "\x78\x9c\x63\x60\xa0\x0c\x00\x00\x00\x40\x00\x01"
	const n = 3000
	var dir, data []byte
	off := 44 + 20*n
	for i := range n {
		for _, v := range []int{i + 1, off + len(data), len(z), 64, 0} {
			dir = binary.BigEndian.AppendUint32(dir, uint32(v))
		}
		data = append(data, z...)
	}
	head := make([]byte, 44)
	copy(head, "wOFF")
	binary.BigEndian.PutUint32(head[4:], 0x00010000)
	binary.BigEndian.PutUint32(head[8:], uint32(off+len(data)))
	binary.BigEndian.PutUint16(head[12:], n)
	font := bytesOf(head, dir, data)
	if mb := allocatedMB(func() {
		if _, err := UnwrapWebFont(font); err != nil {
			t.Fatal(err)
		}
	}); mb > 30 {
		t.Errorf("%d MB for %d tables of 64 bytes", mb, n)
	}
}

func TestSaraAmInOneCluster(t *testing.T) {
	f, err := Parse(ft.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	text := "\u0E01" + strings.Repeat("\u0E48\u0E33", 2000)
	s := NewShaper()
	var run Run
	if err := s.Shape(&run, text, f, WithGraphemeClusters()); err != nil {
		t.Fatal(err)
	}
	for _, c := range run.Clusters {
		if c != 0 {
			t.Fatalf("cluster %d in one grapheme", c)
		}
	}
	if got := s.shaper(kindThaiLao).(*complexshape.ThaiLao).Walked(); got > 2*len(run.Clusters) {
		t.Errorf("walked %d cluster values for %d glyphs", got, len(run.Clusters))
	}
}

// A plain run has no budget, so a set of thousands of ligatures leaves it to
// the engine that has one.
func TestLongLigatureSetLeavesThePlainPath(t *testing.T) {
	for _, tc := range []struct {
		entries int
		fast    bool
	}{{8, true}, {30000, false}} {
		set := words(tc.entries)
		for range tc.entries {
			set = append(set, words(0xFFFF)...)
		}
		sub := bytesOf(words(1, 8, 1, 14), words(1, 1, 1), set)
		f, err := Parse(ft.With(ft.TrueType(), ft.Table{Tag: "GSUB", Data: sharedLayoutTable(1, []int{0}, bytesOf(words(4, 0, 1, 8), sub))}))
		if err != nil {
			t.Fatal(err)
		}
		s := NewShaper()
		var run Run
		if err := s.Shape(&run, strings.Repeat("A", 100), f); err != nil {
			t.Fatal(err)
		}
		if got := s.fastHits == 1; got != tc.fast {
			t.Errorf("%d entries: plain path %v, want %v", tc.entries, got, tc.fast)
		}
	}
}
