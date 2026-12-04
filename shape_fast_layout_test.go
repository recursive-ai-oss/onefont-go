package onefont

import (
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// Layout tables built by hand, to put the fast path in front of lookup
// shapes the real fonts of the corpus do not have: second-glyph values,
// class pairs, several subtables and lookups, ligature order, extensions.

type testLookup struct {
	typ, flag int
	subs      [][]byte
	ext       bool
}

type testFeature struct {
	tag     string
	lookups []int
}

// layoutTable builds a GSUB or GPOS table with a default script that lists
// every feature.
func layoutTable(gpos bool, features []testFeature, lookups []testLookup) []byte {
	var featIdx []int
	for i := range features {
		featIdx = append(featIdx, i)
	}
	langSys := join(be16(0, 0xFFFF, len(features)), be16(featIdx...))
	script := join(be16(4, 0), langSys)
	scriptList := join(be16(1), []byte("DFLT"), be16(8), script)

	var featTables [][]byte
	for _, f := range features {
		featTables = append(featTables, join(be16(0, len(f.lookups)), be16(f.lookups...)))
	}
	featHdr := 2 + 6*len(features)
	featureList := be16(len(features))
	off := featHdr
	for i, f := range features {
		featureList = join(featureList, []byte(f.tag), be16(off))
		off += len(featTables[i])
	}
	for _, ft := range featTables {
		featureList = join(featureList, ft)
	}

	ext := 7
	if gpos {
		ext = 9
	}
	var lookupTables [][]byte
	for _, l := range lookups {
		typ := l.typ
		subs := l.subs
		if l.ext {
			typ = ext
			// Each wrapper is 8 bytes, followed by its subtable.
			var wrapped [][]byte
			for _, s := range subs {
				wrapped = append(wrapped, join(be16(1, l.typ, 0, 8), s))
			}
			subs = wrapped
		}
		hdr := 6 + 2*len(subs)
		lt := join(be16(typ, l.flag, len(subs)))
		o := hdr
		for _, s := range subs {
			lt = join(lt, be16(o))
			o += len(s)
		}
		for _, s := range subs {
			lt = join(lt, s)
		}
		lookupTables = append(lookupTables, lt)
	}
	lookupList := be16(len(lookups))
	o := 2 + 2*len(lookups)
	for _, lt := range lookupTables {
		lookupList = join(lookupList, be16(o))
		o += len(lt)
	}
	for _, lt := range lookupTables {
		lookupList = join(lookupList, lt)
	}
	hdr := 10
	return join(be16(1, 0, hdr, hdr+len(scriptList), hdr+len(scriptList)+len(featureList)), scriptList, featureList, lookupList)
}

func cov1(gids ...int) []byte { return join(be16(1, len(gids)), be16(gids...)) }

// pairFormat1 is a PairPos subtable whose pairs are (first, second, v1, v2)
// with one value each in the first and second records (xAdvance).
func pairFormat1(vf1, vf2 int, pairs [][4]int) []byte {
	var firsts []int
	sets := map[int][][4]int{}
	for _, p := range pairs {
		if _, ok := sets[p[0]]; !ok {
			firsts = append(firsts, p[0])
		}
		sets[p[0]] = append(sets[p[0]], p)
	}
	// Coverage needs ascending glyphs.
	for i := range firsts {
		for j := i + 1; j < len(firsts); j++ {
			if firsts[j] < firsts[i] {
				firsts[i], firsts[j] = firsts[j], firsts[i]
			}
		}
	}
	cov := cov1(firsts...)
	hdr := 10 + 2*len(firsts)
	sub := be16(1, hdr, vf1, vf2, len(firsts))
	var setData [][]byte
	o := hdr + len(cov)
	for _, f := range firsts {
		ps := sets[f]
		d := be16(len(ps))
		for _, p := range ps {
			d = join(d, be16(p[1]))
			if vf1 != 0 {
				d = join(d, be16(p[2]))
			}
			if vf2 != 0 {
				d = join(d, be16(p[3]))
			}
		}
		setData = append(setData, d)
		sub = join(sub, be16(o))
		o += len(d)
	}
	sub = join(sub, cov)
	for _, d := range setData {
		sub = join(sub, d)
	}
	return sub
}

func layoutFace(t testing.TB, gsub, gpos []byte) *Face {
	var tables []fonttest.Table
	if gsub != nil {
		tables = append(tables, fonttest.Table{Tag: "GSUB", Data: gsub})
	}
	if gpos != nil {
		tables = append(tables, fonttest.Table{Tag: "GPOS", Data: gpos})
	}
	return mustParse(t, withTables(t, fonttest.Cover("ABCDEF "), tables...))
}

var layoutTexts = []string{"A", "AB", "ABA", "ABAB", "BABA", "ABC", "ABCABC", "CBA", "AAAA", "BBBB", "ABCDEF", "FEDCBA", "A B C", "ABBA", "CABBAGE", "AB AB", "ACE BDF", "EEEF"}

func checkLayoutFace(t *testing.T, name string, f *Face, wantFast bool) {
	t.Helper()
	p := newFastPair()
	for _, text := range layoutTexts {
		for on, opts := range fastOptionSets {
			if d := p.check(text, f, opts...); d != "" {
				t.Fatalf("%s %s %q: %s", name, on, text, d)
			}
		}
	}
	if wantFast && p.hits == 0 {
		t.Errorf("%s: the fast path never ran", name)
	}
	if !wantFast && p.hits >= p.runs {
		t.Errorf("%s: every run took the fast path", name)
	}
}

func TestFastPathPairLookups(t *testing.T) {
	// Glyphs: A=1 B=2 C=3 D=4 E=5 F=6, space=7.
	kern := func(lookups ...testLookup) *Face {
		return layoutFace(t, nil, layoutTable(true, []testFeature{{"kern", seq(len(lookups))}}, lookups))
	}
	neg := func(v int) int { return v & 0xFFFF }
	// Values on the second glyph as well: the pass continues after it.
	second := testLookup{typ: 2, subs: [][]byte{pairFormat1(0x0004, 0x0004, [][4]int{{1, 2, neg(-40), 25}, {2, 1, neg(-10), 5}, {2, 3, 7, 7}})}}
	checkLayoutFace(t, "second value", kern(second), true)
	// Two lookups apply one after the other, and two subtables in one lookup:
	// the first that has the pair decides.
	a := testLookup{typ: 2, subs: [][]byte{pairFormat1(0x0004, 0, [][4]int{{1, 2, neg(-30), 0}}), pairFormat1(0x0004, 0, [][4]int{{1, 2, neg(-99), 0}, {2, 3, 12, 0}})}}
	b := testLookup{typ: 2, subs: [][]byte{pairFormat1(0x0004, 0, [][4]int{{2, 3, neg(-5), 0}, {3, 1, 3, 0}})}}
	checkLayoutFace(t, "two lookups", kern(a, b), true)
	// Marks ignored (the only flag a plain run may have), and an extension.
	ign := a
	ign.flag = 0x8
	checkLayoutFace(t, "ignore marks", kern(ign, b), true)
	ext := a
	ext.ext = true
	checkLayoutFace(t, "extension", kern(ext), true)
	// A flag that skips base glyphs needs glyph classes: the general path.
	skipBase := a
	skipBase.flag = 0x2
	checkLayoutFace(t, "ignore bases", kern(skipBase), false)
}

func seq(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = i
	}
	return s
}

func TestFastPathClassPairs(t *testing.T) {
	// Class 1 of the first glyph: A and B; classes of the second: A is 1, B is 2.
	cd1 := join(be16(1, 1, 2, 1, 1))
	cd2 := join(be16(1, 1, 2, 1, 2))
	records := be16(0, 0, 0, 0, 0xFFEC, 0xFFD8)
	cov := cov1(1, 2)
	sub := join(be16(2, 16+len(records), 0x0004, 0, 16+len(records)+len(cov), 16+len(records)+len(cov)+len(cd1), 2, 3), records, cov, cd1, cd2)
	gpos := layoutTable(true, []testFeature{{"kern", []int{0}}}, []testLookup{{typ: 2, subs: [][]byte{sub}}})
	checkLayoutFace(t, "class pairs", layoutFace(t, nil, gpos), true)
}

func TestFastPathSubstitutions(t *testing.T) {
	lig := func(glyph int, comps ...int) []byte { return join(be16(glyph, len(comps)+1), be16(comps...)) }
	ligSub := func(first int, ligs ...[]byte) []byte {
		cov := cov1(first)
		set := be16(len(ligs))
		o := 2 + 2*len(ligs)
		for _, l := range ligs {
			set = join(set, be16(o))
			o += len(l)
		}
		for _, l := range ligs {
			set = join(set, l)
		}
		return join(be16(1, 8, 1, 8+len(cov)), cov, set)
	}
	tt := func(gsub []byte) *Face { return layoutFace(t, gsub, nil) }
	// The longer ligature listed first wins.
	long := testLookup{typ: 4, subs: [][]byte{ligSub(1, lig(6, 2, 1), lig(5, 2))}}
	checkLayoutFace(t, "ligature order", tt(layoutTable(false, []testFeature{{"liga", []int{0}}}, []testLookup{long})), true)
	// One listed first shadows the longer one.
	short := testLookup{typ: 4, subs: [][]byte{ligSub(1, lig(5, 2), lig(6, 2, 1))}}
	checkLayoutFace(t, "ligature shadowed", tt(layoutTable(false, []testFeature{{"liga", []int{0}}}, []testLookup{short})), true)
	// A one-component "ligature" is a single substitution.
	oneComp := testLookup{typ: 4, subs: [][]byte{ligSub(3, join(be16(4, 1)))}}
	// Single substitutions in delta and array formats; each lookup acts on the
	// output of the one before.
	deltaSub := join(be16(1, 6, 2), cov1(1, 2)) // A to C, B to D
	arraySub := join(be16(2, 8, 2, 6, 5), cov1(3, 4))
	singles := testLookup{typ: 1, subs: [][]byte{deltaSub}}
	arr := testLookup{typ: 1, subs: [][]byte{arraySub}}
	lig2 := testLookup{typ: 4, subs: [][]byte{ligSub(6, lig(2, 5))}}
	gsub := layoutTable(false, []testFeature{{"liga", []int{0, 1, 2, 3}}}, []testLookup{singles, arr, lig2, oneComp})
	checkLayoutFace(t, "single, array, ligature, one component", tt(gsub), true)
	ext := singles
	ext.ext = true
	e2 := long
	e2.ext = true
	checkLayoutFace(t, "extensions", tt(layoutTable(false, []testFeature{{"liga", []int{0, 1}}}, []testLookup{ext, e2})), true)

	// A lookup type the fast path leaves to the general engine, covering a
	// glyph of some texts: those are shaped there, the others still take
	// the fast path. A MultipleSubst turns B into E and C.
	multiSub := join(be16(1, 14, 1, 8), be16(2, 5, 3), cov1(2))
	multi := testLookup{typ: 2, subs: [][]byte{multiSub}}
	f := tt(layoutTable(false, []testFeature{{"liga", []int{0, 1}}}, []testLookup{long, multi}))
	checkLayoutFace(t, "multiple substitution", f, true)
}

// The kern table of a font with no GPOS is applied by the fast path too.
func TestFastPathLegacyKern(t *testing.T) {
	f := mustParse(t, fonttest.TrueType())
	p := newFastPair()
	for _, text := range []string{"AB", "ABC", "ABCABC", "BC", "CB", "AAB", "ABBC"} {
		for on, opts := range fastOptionSets {
			if d := p.check(text, f, opts...); d != "" {
				t.Fatalf("%s %q: %s", on, text, d)
			}
		}
	}
	if p.hits == 0 {
		t.Fatal("the fast path never ran")
	}
}

// A glyph that GDEF classes as a mark has its advance zeroed and takes part
// in attachment, so a run with it is shaped by the general engine.
func TestFastPathMarkClassGlyph(t *testing.T) {
	classDef := be16(2, 1, 2, 2, 3) // glyph 2 (B) is a mark
	gdef := join(be16(1, 0, 12, 0, 0, 0), classDef)
	kern := testLookup{typ: 2, subs: [][]byte{pairFormat1(0x0004, 0, [][4]int{{1, 3, 0xFFF0, 0}})}}
	gpos := layoutTable(true, []testFeature{{"kern", []int{0}}}, []testLookup{kern})
	data := withTables(t, fonttest.Cover("ABCDEF "), fonttest.Table{Tag: "GDEF", Data: gdef}, fonttest.Table{Tag: "GPOS", Data: gpos})
	f := mustParse(t, data)
	p := newFastPair()
	for _, text := range layoutTexts {
		if d := p.check(text, f, WithDirection(DirectionLTR)); d != "" {
			t.Fatalf("%q: %s", text, d)
		}
	}
	var r Run
	if err := p.fast.Shape(&r, "AB", f, WithDirection(DirectionLTR)); err != nil {
		t.Fatal(err)
	}
	if r.AdvanceX[1] != 0 {
		t.Errorf("the mark glyph kept its advance %d", r.AdvanceX[1])
	}
	if p.hits == 0 || p.hits >= p.runs {
		t.Errorf("%d of %d runs took the fast path; those without the mark glyph should", p.hits, p.runs)
	}
}

// A plan whose lookups could use up the engine's work budget is left to the
// engine, which then stops applying lookups exactly where it always did; and
// a substitution that produces a glyph the font does not have is too.
func TestFastPathBudgetAndOutOfRange(t *testing.T) {
	var lookups []testLookup
	var idx []int
	for i := range 40 {
		sub := pairFormat1(0x0004, 0, [][4]int{{1, 2, 0xFFFB, 0}})
		lookups = append(lookups, testLookup{typ: 2, subs: [][]byte{sub, sub, sub, sub, sub}})
		idx = append(idx, i)
	}
	gpos := layoutTable(true, []testFeature{{"kern", idx}}, lookups)
	f := layoutFace(t, nil, gpos)
	checkLayoutFace(t, "many lookups", f, false)
	s := NewShaper()
	var r Run
	if err := s.Shape(&r, "AB", f, WithDirection(DirectionLTR)); err != nil {
		t.Fatal(err)
	}
	if s.fastHits != 0 {
		t.Error("a plan with that much work per glyph took the fast path")
	}

	big := testLookup{typ: 1, subs: [][]byte{join(be16(1, 6, 1000), cov1(1))}}
	gsub := layoutTable(false, []testFeature{{"liga", []int{0}}}, []testLookup{big})
	checkLayoutFace(t, "glyph out of range", layoutFace(t, gsub, nil), true)
}
