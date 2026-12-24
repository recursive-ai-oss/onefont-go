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
	// The deltas of 2004 points cleared, then 8 tuples over them with one axis
	// each, for one glyph.
	if got := in.cache.Load().spent.Load(); got != 2004+8*(2004+1) {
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

// sharedGlyphFont maps used characters from U+4E00 to as many glyphs, all of
// which point at one glyph of the given points and at one block of variation
// data, with a tuple that applies at peak 1 and not at peak -1.
func sharedGlyphFont(points, used int, peak float64) []byte {
	pts := make([]ft.GlyphPoint, points)
	for i := range pts {
		pts[i] = ft.GlyphPoint{On: true}
	}
	g := ft.SimpleGlyph([]int{points - 1}, pts, nil)
	for len(g)%4 != 0 {
		g = append(g, 0)
	}
	dz := make([]int, points+4)
	one := ft.Gvar(1, nil, []ft.GvarGlyph{{Tuples: []ft.Tuple{{Peak: []float64{peak}, DX: dz, DY: dz}}}})
	be := binary.BigEndian
	data := one[be.Uint32(one[16:]):]
	// Offsets that alternate between the two ends make every odd glyph the
	// whole block.
	n := 2 * used
	start := uint32(20 + 4*(n+1))
	gvar := be.AppendUint32(words(1, 0, 1, 0), start)
	gvar = be.AppendUint32(append(gvar, words(n, 1)...), start)
	var loca []byte
	for i := range n + 1 {
		var a, b int
		if i >= 2 && i%2 == 0 {
			a, b = len(data), len(g)
		}
		gvar = be.AppendUint32(gvar, uint32(a))
		loca = be.AppendUint32(loca, uint32(b))
	}
	cmap := words(12, 0)
	for _, v := range []int{16 + 12*used, 0, used} {
		cmap = be.AppendUint32(cmap, uint32(v))
	}
	for i := range used {
		for _, v := range []int{0x4E00 + i, 0x4E00 + i, 2*i + 1} {
			cmap = be.AppendUint32(cmap, uint32(v))
		}
	}
	return ft.With(ft.Custom(make([][]byte, n), ft.CmapSub{Plat: 3, Enc: 10, Data: cmap}),
		ft.Table{Tag: "glyf", Data: g}, ft.Table{Tag: "loca", Data: loca},
		ft.Table{Tag: "fvar", Data: ft.Fvar([]ft.AxisDef{{Tag: "wght", Min: 100, Def: 400, Max: 900, NameID: 256}})},
		ft.Table{Tag: "gvar", Data: append(gvar, data...)})
}

func TestGlyphsSharingOneBlockShareOneBudget(t *testing.T) {
	const points, used = 60000, 700
	in := bold(t, sharedGlyphFont(points, used, 1))
	text := make([]rune, used)
	for i := range text {
		text[i] = rune(0x4E00 + i)
	}
	run, err := Shape(string(text), in)
	if err != nil || len(run.Glyphs) != used {
		t.Fatal(len(run.Glyphs), err)
	}
	// Glyph by glyph the work is small; all of them stop at the budget, which
	// the last one may pass.
	if got := in.cache.Load().spent.Load(); got < maxGlyphWork || got > maxGlyphWork+4*points {
		t.Errorf("spent %d, want the budget of %d", got, maxGlyphWork)
	}
}

func TestTuplesThatDoNotApplyAreCounted(t *testing.T) {
	// No delta is ever added, yet each glyph reads all its points.
	const points, used = 60000, 20
	in := bold(t, sharedGlyphFont(points, used, -1))
	s := NewShaper()
	s.face, s.inst = in.face, in
	for i := range used {
		s.glyphBox(uint32(2*i + 1))
	}
	if got := in.cache.Load().spent.Load(); got < points*used {
		t.Errorf("spent %d for %d glyphs of %d points", got, used, points)
	}
}

func TestFailedGlyphProgramsRunOnce(t *testing.T) {
	// Advances: the second tuple of the glyph lies outside its data, after the
	// first one has been applied.
	data := gvarFont(2000, 2)
	i := bytes.Index(data, []byte{0, 2, 0, 16})
	if i < 0 {
		t.Fatal("no tuple headers")
	}
	binary.BigEndian.PutUint16(data[i+10:], 0xFFFF)
	in := bold(t, data)
	if _, err := Shape("A", in); err != nil {
		t.Fatal(err)
	}
	once := in.cache.Load().spent.Load()
	run, err := Shape(strings.Repeat("A", 300), in)
	if err != nil || run.AdvanceX[299] != in.face.Advance(1) {
		t.Fatal("advance", run.AdvanceX[299], err)
	}
	if got := in.cache.Load().spent.Load(); once == 0 || got != once {
		t.Errorf("spent %d, then %d for 300 more of the glyph", once, got)
	}

	// Mark placement: a subroutine that calls itself until the nesting limit.
	bad := ft.CharString(-107, ft.OpCallsubr)
	f, err := Parse(ft.CustomCFF([][]byte{bad, bad, bad, bad}, nil, [][]byte{bad}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.GlyphPath(1); err == nil {
		t.Fatal("the charstring should fail")
	}
	if _, err := Shape("A\u0301", f); err != nil {
		t.Fatal(err)
	}
	once = f.boxes.Load().spent.Load()
	if _, err := Shape("A"+strings.Repeat("\u0301", 500), f); err != nil {
		t.Fatal(err)
	}
	if got := f.boxes.Load().spent.Load(); once == 0 || got != once {
		t.Errorf("spent %d, then %d for 500 more of the mark", once, got)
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

func TestGlyphBoundsKeepNoOutline(t *testing.T) {
	// Keeping the outlines allocates near 800 MB. The bound leaves room for
	// the race detector, which drops pooled buffers.
	f, err := Parse(sharedGlyphFont(60000, 100, 1))
	if err != nil {
		t.Fatal(err)
	}
	if mb := allocatedMB(func() {
		for i := range 100 {
			if _, _, err := f.GlyphBounds(GlyphID(2*i + 1)); err != nil {
				t.Fatal(err)
			}
		}
	}); mb > 200 {
		t.Errorf("%d MB to measure 100 glyphs of 60,000 points", mb)
	}
}

// cidFont is a CFF table with fds Font DICTs that all name a Private DICT of
// size bytes, at the same place or each one byte pair further on.
func cidFont(fds, size, shift int) []byte {
	dict := func(v int) []byte { return binary.BigEndian.AppendUint32([]byte{29}, uint32(v)) }
	index := func(items ...[]byte) []byte {
		offs, data := words(len(items)), []byte{}
		offs = append(offs, 4)
		offs = binary.BigEndian.AppendUint32(offs, 1)
		for _, it := range items {
			data = append(data, it...)
			offs = binary.BigEndian.AppendUint32(offs, uint32(len(data)+1))
		}
		return append(offs, data...)
	}
	chars := index([]byte{14})
	build := func(csOff, fdOff, selOff int) []byte {
		top := bytesOf(dict(391), dict(392), dict(0), []byte{12, 30},
			dict(csOff), []byte{17}, dict(fdOff), []byte{12, 36}, dict(selOff), []byte{12, 37})
		return bytesOf([]byte{1, 0, 4, 1}, index([]byte("a")), index(top), words(0), words(0))
	}
	csOff := len(build(0, 0, 0))
	fdOff := csOff + len(chars)
	var list [][]byte
	for range fds {
		list = append(list, make([]byte, 11))
	}
	privOff := fdOff + len(index(list...))
	for i := range list {
		list[i] = bytesOf(dict(size), dict(privOff+i*shift), []byte{18})
	}
	// Each pair of bytes is the number zero and an operator.
	priv := bytes.Repeat([]byte{139, 10}, (size+fds*shift)/2)
	return bytesOf(build(csOff, fdOff, privOff+len(priv)), chars, index(list...), priv, []byte{0, 0})
}

func TestSharedPrivateDictsReadWithinBounds(t *testing.T) {
	// One DICT named 256 times is read once.
	c, err := parseCFF(cidFont(256, 200000, 0))
	if err != nil || len(c.privs) != 256 {
		t.Fatal(err)
	}
	// 256 DICTs that overlap but for two bytes are more than the table can
	// honestly hold.
	if _, err := parseCFF(cidFont(256, 200000, 2)); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("overlapping Private DICTs: %v", err)
	}
}

// A syllable no writing system has is left in the order of the text.
func TestEndlessSyllableIsNotReordered(t *testing.T) {
	// A face with a Devanagari script gets the Indic shaper.
	nothing := words(1, 0, 1, 8, 2, 8, 1, 900, 1, 0)
	gsub := bytes.Replace(sharedLayoutTable(1, []int{0}, nothing), []byte("DFLT"), []byte("dev2"), 1)
	f, err := Parse(ft.With(ft.Custom(make([][]byte, 4), ft.CmapSub{Plat: 3, Enc: 1, Data: ft.Raw.Cmap4(map[int]int{0x915: 1, 0x94D: 2, 0x93F: 3})}),
		ft.Table{Tag: "GSUB", Data: gsub}))
	if err != nil {
		t.Fatal(err)
	}
	// Devanagari vowel I is drawn before the consonant it follows.
	for _, n := range []int{1, 150} {
		text := strings.Repeat("\u0915\u094d", n) + "\u0915\u093f"
		run, err := Shape(text, f, WithScript("Deva"))
		if err != nil {
			t.Fatal(err)
		}
		// Glyph 3 is the vowel, 1 the consonant.
		moved := run.Glyphs[len(run.Glyphs)-1] == 1
		if moved != (n == 1) {
			t.Errorf("%d half consonants: reordered %v", n, moved)
		}
	}
}

// A roll counts as many operators as values it moves, so a charstring of rolls
// of the whole stack stops at the operator limit.
func TestRollCountsTheValuesItMoves(t *testing.T) {
	font := func(rolls int) *Face {
		sub := []byte{}
		for range 40 {
			sub = append(sub, ft.CharString(0)...)
		}
		for range rolls {
			sub = append(sub, ft.CharString(40, 1, []byte{12, 30})...)
		}
		for range 40 {
			sub = append(sub, 12, 18) // drop
		}
		f, err := Parse(ft.CustomCFF([][]byte{nil, append(sub, ft.CharString(ft.OpEndchar)...)}, nil, nil))
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	if _, err := font(1000).GlyphPath(1); err != nil {
		t.Errorf("1,000 rolls of 40 values: %v", err)
	}
	// 30,000 tokens, but 400,000 values moved.
	if _, err := font(10000).GlyphPath(1); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("10,000 rolls of 40 values: %v, want the operator limit", err)
	}
}

func TestRollRotates(t *testing.T) {
	for j, want := range map[int][2]float32{1: {14, 21}, -1: {12, 23}} {
		cs := ft.CharString(10, 20, ft.OpRmoveto, 1, 2, 3, 4, 4, j, []byte{12, 30}, []byte{5}, ft.OpEndchar)
		f, err := Parse(ft.CustomCFF([][]byte{nil, cs}, nil, nil))
		if err != nil {
			t.Fatal(err)
		}
		p, err := f.GlyphPath(1)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Segments[1].Pts[0]; got.X != want[0] || got.Y != want[1] {
			t.Errorf("roll by %d: line to %v, want %v", j, got, want)
		}
	}
}
