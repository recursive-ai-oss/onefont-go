package otlayout

// Each test bounds the work a table can ask for, never the time.

import (
	"encoding/binary"
	"testing"
)

func w16(v ...int) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint16(b, uint16(x))
	}
	return b
}

func oneGlyph(ids ...uint32) *Buffer {
	b := &Buffer{}
	for i, g := range ids {
		b.Add(0, g, uint32(i))
		b.Mask[i] = ^uint32(0)
	}
	return b
}

// Entries a ligature set cannot use are work too: a set can hold 65535.
func TestBrokenLigatureEntriesCost(t *testing.T) {
	const n = 30000
	// LigatureSubst: coverage of glyph 1, one set of n entries past the table.
	set := w16(n)
	for range n {
		set = append(set, w16(0xFFFF)...)
	}
	st := append(w16(1, 8, 1, 14), w16(1, 1, 1)...)
	st = append(st, set...)
	c := ctx{b: oneGlyph(1), ops: 1000}
	if c.gsubLigature(st) || c.ops < -1 || c.ops > 0 {
		t.Errorf("ops left %d after %d broken entries, want the budget spent and no further", c.ops, n)
	}
}

// A lookup record can send the position across a match as long as the run.
func TestMovedGlyphsCost(t *testing.T) {
	ids := make([]uint32, 1000)
	c := ctx{b: oneGlyph(ids...), gsub: true, ops: 10000}
	c.b.ensureOut()
	c.moveTo(900)
	c.moveTo(0)
	if c.ops > 10000-1800 {
		t.Errorf("ops %d after moving 1800 glyphs", c.ops)
	}
}

// A cluster as long as the text is not walked at every merge inside it.
func TestMergeInsideLongCluster(t *testing.T) {
	c := make([]uint32, 1000)
	if walked := mergeClusters(c, 0, 500, 502); walked != 0 {
		t.Errorf("walked %d values that all match", walked)
	}
	for i := range c {
		c[i] = 5
	}
	c[500] = 3
	if walked := mergeClusters(c, 0, 500, 502); walked != 498 || c[999] != 3 || c[499] != 5 {
		t.Errorf("walked %d, c[999]=%d c[499]=%d", walked, c[999], c[499])
	}
}

// Records of FeatureVariations can share one condition set.
func TestConditionsRead(t *testing.T) {
	const recs, conds = 2000, 2000
	// header, records, two condition sets: one that fails at its last
	// condition and, for the last record, the empty one.
	fv := w16(1, 0, 0, recs)
	set := 8 + 8*recs
	for i := range recs {
		off := set
		if i == recs-1 {
			off = 0
		}
		fv = append(fv, w16(0, off, 0, 1)...)
	}
	fv = append(fv, w16(conds)...)
	for i := range conds {
		off := 2 + 4*conds
		if i == conds-1 {
			off += 8
		}
		fv = append(fv, w16(0, off)...)
	}
	fv = append(fv, w16(1, 0, 0xC000, 0x4000)...) // holds everywhere
	fv = append(fv, w16(1, 0, 0x4000, 0x4000)...) // holds only at +1
	table := &Table{featVars: fv}
	if got := table.featureSubstitution(nil); got != nil {
		t.Error("read four million conditions to reach the last record")
	}
}

// The rules and subtables of one glyph stop when the budget does.
func TestRulesStopWithTheBudget(t *testing.T) {
	set := w16(30000)
	for range 30000 {
		set = append(set, w16(2+60000)...)
	}
	// A rule of two glyphs that never matches.
	set = append(set, w16(2, 0, 9)...)
	c := ctx{b: oneGlyph(1, 1), ops: 100}
	var m ruleMatch
	c.tryRuleSet(set, &m, false, matchGlyph, nil, nil, nil)
	if c.ops < -2 {
		t.Errorf("ops %d: rules went on past the budget", c.ops)
	}
}

// A variation delta costs as much as its row has regions, up to 65535.
func TestVariationDeltaCosts(t *testing.T) {
	const regions = 8000
	gdef := w16(1, 3, 0, 0, 0, 0, 0, 0, 18)
	// ItemVariationStore: header, one region list of one axis, one data set.
	store := w16(1, 0, 12, 1, 0, 16+6*regions)
	store = append(store, w16(1, regions)...)
	for range regions {
		store = append(store, w16(0, 0x4000, 0x4000)...)
	}
	store = append(store, w16(1, 0, regions)...)
	for i := range regions {
		store = append(store, w16(i)...)
	}
	store = append(store, make([]byte, regions)...)
	c := ctx{gdef: ParseGDEF(append(gdef, store...)), coords: []int16{0x4000}, varOn: true, ops: 1000}
	if c.gdef.VarStore() == nil {
		t.Fatal("no variation store")
	}
	c.deviceDelta(w16(0, 0, 0x8000))
	if want := 1000 - regions/16; c.ops != want {
		t.Errorf("ops %d after a delta of %d regions, want %d", c.ops, regions, want)
	}
}

// What one plan takes from a table is bounded: here 100 lookups that each list
// 30000 subtables, all at the same bytes.
func TestPlanSubtables(t *testing.T) {
	const lookups, subtables = 100, 30000
	script := append([]byte("DFLT"), w16(8, 4, 0, 0, 0xFFFF, 1, 0)...)
	feat := w16(0, lookups)
	for i := range lookups {
		feat = append(feat, w16(i)...)
	}
	scripts := append(w16(1), script...)
	feats := append(append(append(w16(1), "test"...), w16(8)...), feat...)
	list := w16(lookups)
	for range lookups {
		list = append(list, w16(2+2*lookups)...)
	}
	list = append(list, w16(1, 0, subtables)...)
	for range subtables {
		list = append(list, w16(6+2*subtables)...)
	}
	list = append(list, w16(1, 6, 1, 1, 1, 900)...)
	data := w16(1, 0, 10, 10+len(scripts), 10+len(scripts)+len(feats))
	data = append(append(append(data, scripts...), feats...), list...)
	tbl, err := ParseTable(data, false)
	if err != nil {
		t.Fatal(err)
	}
	pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
	pb.EnableFeature(TagOf("test"))
	planned := 0
	for _, s := range pb.Build(nil).tables[GSUB].stages {
		planned += len(s.lookups)
	}
	if want := maxPlanSubtables / subtables; planned != want {
		t.Errorf("%d lookups planned, want %d", planned, want)
	}
}

// One table does no more than maxTableWork in a call, however much a run of
// that length would be granted.
func TestTableWorkPerCall(t *testing.T) {
	const long = 1 << 24 // glyphs of a run that asks for more than the cap
	b := &Buffer{}
	if got := b.grant(poolGSUB, long, 64, 0, long*64); got != maxTableWork {
		t.Errorf("a run alone is granted %d, want %d", got, maxTableWork)
	}
	b.Pool = &Pool{}
	got := b.grant(poolGSUB, long, 64, 0, long*64)
	b.spend(poolGSUB, got, 10)
	if next := b.grant(poolGSUB, long, 64, 0, long*64); got != maxTableWork || next != 10 {
		t.Errorf("granted %d and then %d, want %d and then 10", got, next, maxTableWork)
	}
}

// The lookup indices a plan reads from features are bounded: after four lists
// of 65535, a fifth is read only for its first four entries.
func TestPlanIndices(t *testing.T) {
	const listed, features = 65535, 5
	// One language system naming all the features; the first four share one
	// list of lookup 0, and the last one names lookup 1 as its tenth entry.
	scripts := append(w16(1), "DFLT"...)
	scripts = append(scripts, w16(8, 4, 0, 0, 0xFFFF, features, 0, 1, 2, 3, 4)...)
	// The last feature's short list comes first: offsets are 16 bits.
	records := 2 + 6*features
	last, shared := records, records+24
	feats := w16(features)
	for i := range features {
		off := shared
		if i == features-1 {
			off = last
		}
		feats = append(feats, 'f', 'e', 'a', byte('0'+i))
		feats = append(feats, w16(off)...)
	}
	feats = append(feats, w16(0, 10, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1)...)
	feats = append(feats, w16(0, listed)...)
	feats = append(feats, make([]byte, 2*listed)...)
	// Two lookups of one subtable each. They sit before the long lists.
	list := w16(2, 6, 14, 1, 0, 1, 14, 1, 0, 1, 6, 1, 6, 1, 1, 1, 900)
	data := w16(1, 0, 10, 10+len(scripts)+len(list), 10+len(scripts))
	data = append(append(append(data, scripts...), list...), feats...)
	tbl, err := ParseTable(data, false)
	if err != nil {
		t.Fatal(err)
	}
	pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
	for i := range features {
		pb.EnableFeature(TagOf("fea" + string(rune('0'+i))))
	}
	var planned []int
	for _, s := range pb.Build(nil).tables[GSUB].stages {
		for _, l := range s.lookups {
			planned = append(planned, l.index)
		}
	}
	if len(planned) != 1 || planned[0] != 0 {
		t.Errorf("lookups planned %v, want only the first", planned)
	}
}
