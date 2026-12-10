package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// morxFont is a face with the characters A to J as glyphs 1 to 10 and the
// given morx table, and no GSUB.
func morxFont(t testing.TB, morx []byte) *Face {
	t.Helper()
	return mustParse(t, fonttest.With(fonttest.Cover("ABCDEFGHIJ"), fonttest.Table{Tag: "morx", Data: morx}))
}

func shapeIDs(t testing.TB, f *Face, text string) ([]GlyphID, []int) {
	t.Helper()
	r, err := Shape(text, f)
	if err != nil {
		t.Fatal(err)
	}
	return r.Glyphs, r.Clusters
}

// letterClasses maps glyphs 1..10 (A..J) to classes 4..13.
func letterClasses() []byte {
	m := map[int]int{}
	for g := 1; g <= 10; g++ {
		m[g] = g + 3
	}
	return fonttest.AATLookup6(m)
}

const nCls = 14

func TestMorxNoncontextualLookupFormats(t *testing.T) {
	lookups := map[string][]byte{
		"0":   fonttest.AATLookup0([]int{0, 5, 2, 3}),
		"2":   fonttest.AATLookup2(fonttest.AATSegment{First: 1, Last: 1, Value: 5}),
		"4":   fonttest.AATLookup4(fonttest.AATSegment{First: 1, Last: 2, Values: []int{5, 2}}),
		"6":   fonttest.AATLookup6(map[int]int{1: 5}),
		"8":   fonttest.AATLookup8(1, []int{5, 2}),
		"10":  fonttest.AATLookup10(1, 1, []int{5, 2}),
		"10b": fonttest.AATLookup10(4, 1, []int{5, 2}),
	}
	for name, l := range lookups {
		f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 4, Body: l}))
		got, cl := shapeIDs(t, f, "ABC")
		if !reflect.DeepEqual(got, []GlyphID{5, 2, 3}) || !reflect.DeepEqual(cl, []int{0, 1, 2}) {
			t.Errorf("format %s: glyphs %v clusters %v", name, got, cl)
		}
	}
	plain := mustParse(t, fonttest.Cover("ABCDEFGHIJ"))
	if got, _ := shapeIDs(t, plain, "ABC"); !reflect.DeepEqual(got, []GlyphID{1, 2, 3}) {
		t.Errorf("without morx: %v", got)
	}
}

func TestMorxLigature(t *testing.T) {
	// A then B: push A, at B push B and perform. Action 0 pops B (adds
	// component[B]), action 1 pops A (adds component[A]), stores and ends.
	comps := make([]int, 12)
	comps[1], comps[2] = 1, 0
	ligs := []int{0, 9}
	body := fonttest.MorxLigature(nCls, letterClasses(),
		[][]int{
			{0, 0, 0, 0, 1, 0}, // state 0: A -> entry 1
			{0, 0, 0, 0, 0, 2}, // state 1: B -> entry 2
		},
		[][]int{
			{0, 0, 0},      // 0: nothing
			{1, 0x8000, 0}, // 1: push A, go to state 1
			{0, 0xA000, 0}, // 2: push B, perform action 0
		},
		[]uint32{0x00000000, 0xC0000000}, comps, ligs)
	f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 2, Body: body}))
	got, cl := shapeIDs(t, f, "ABAB")
	if !reflect.DeepEqual(got, []GlyphID{9, 9}) || !reflect.DeepEqual(cl, []int{0, 2}) {
		t.Errorf("ABAB: %v %v", got, cl)
	}
	got, cl = shapeIDs(t, f, "ACB")
	if !reflect.DeepEqual(got, []GlyphID{1, 3, 2}) {
		t.Errorf("ACB: %v %v", got, cl)
	}
	// The same table run in descending order forms the ligature from the
	// reversed text and the ligature takes the earliest cluster.
	rev := fonttest.MorxLigature(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 0, 1}, {0, 0, 0, 0, 2, 0}},
		[][]int{{0, 0, 0}, {1, 0x8000, 0}, {0, 0xA000, 0}},
		[]uint32{0x00000000, 0xC0000000}, []int{0, 0, 1, 0, 0}, ligs)
	g := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 2, Coverage: 0x40000000, Body: rev}))
	got, cl = shapeIDs(t, g, "AB")
	if len(got) != 1 || got[0] != 9 || cl[0] != 0 {
		t.Errorf("descending AB: %v %v", got, cl)
	}
}

// A three part sequence (as in a family emoji: person, joiner, person) is one
// ligature; a sequence that breaks off leaves its glyphs alone.
func TestMorxLigatureOfThree(t *testing.T) {
	comps := make([]int, 12)
	comps[1] = 1
	// States: 0 -A-> entry 1 (state 1); 1 -B-> entry 2 (state 2); 2 -C-> entry 3.
	body := fonttest.MorxLigature(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1, 0, 0}, {0, 0, 0, 0, 0, 2, 0}, {0, 0, 0, 0, 0, 0, 3}},
		[][]int{{0, 0, 0}, {1, 0x8000, 0}, {2, 0x8000, 0}, {0, 0xA000, 0}},
		[]uint32{0, 0, 0xC0000000}, comps, []int{0, 9})
	f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 2, Body: body}))
	got, cl := shapeIDs(t, f, "ABCDABC")
	if !reflect.DeepEqual(got, []GlyphID{9, 4, 9}) || !reflect.DeepEqual(cl, []int{0, 3, 4}) {
		t.Errorf("ABCDABC: %v %v", got, cl)
	}
	// AB then D: the machine returns to the start without a ligature; the
	// glyphs stay, and a later C does not complete the abandoned sequence.
	got, _ = shapeIDs(t, f, "ABDC")
	if !reflect.DeepEqual(got, []GlyphID{1, 2, 4, 3}) {
		t.Errorf("ABDC: %v", got)
	}
}

func TestMorxRearrangement(t *testing.T) {
	want := map[int]string{
		1: "BCDEA", 2: "EABCD", 3: "EBCDA", 4: "CDEAB", 5: "CDEBA", 6: "DEABC", 7: "EDABC", 8: "DEBCA",
		9: "EDBCA", 10: "ECDAB", 11: "ECDBA", 12: "DECAB", 13: "DECBA", 14: "EDCAB", 15: "EDCBA",
	}
	for verb, w := range want {
		// A marks the first glyph, E marks the last and applies the verb.
		body := fonttest.MorxRearrangement(nCls, letterClasses(),
			[][]int{
				{0, 0, 0, 0, 1, 0, 0, 0, 0}, // state 0: A -> entry 1
				{0, 0, 0, 0, 0, 2, 2, 2, 3}, // state 1: B C D stay, E -> entry 3
			},
			[][]int{{0, 0}, {1, 0x8000}, {1, 0}, {0, 0x2000 | verb}})
		f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 0, Body: body}))
		got, cl := shapeIDs(t, f, "ABCDE")
		var s []byte
		for _, g := range got {
			s = append(s, byte('A'+g-1))
		}
		if string(s) != w {
			t.Errorf("verb %d: %s, want %s", verb, s, w)
		}
		// The rearranged glyphs form one cluster, as the run holds them together.
		if cl[0] != 0 || cl[len(cl)-1] != 0 {
			t.Errorf("verb %d: clusters %v", verb, cl)
		}
	}
}

func TestMorxContextual(t *testing.T) {
	// A sets the mark; B substitutes the marked glyph with table 0 and
	// itself with table 1.
	body := fonttest.MorxContextual(nCls, letterClasses(),
		[][]int{
			{0, 0, 0, 0, 1, 0},
			{0, 0, 0, 0, 0, 2},
		},
		[][]int{
			{0, 0, 0xFFFF, 0xFFFF},
			{1, 0x8000, 0xFFFF, 0xFFFF},
			{0, 0, 0, 1},
		},
		fonttest.AATLookup6(map[int]int{1: 6}), fonttest.AATLookup6(map[int]int{2: 7}))
	f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 1, Body: body}))
	if got, _ := shapeIDs(t, f, "ABC"); !reflect.DeepEqual(got, []GlyphID{6, 7, 3}) {
		t.Errorf("ABC: %v", got)
	}
	// Do not advance: the first look at A only changes state, the second
	// one (same glyph again) substitutes it.
	body = fonttest.MorxContextual(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1}, {0, 0, 0, 0, 2}},
		[][]int{{0, 0, 0xFFFF, 0xFFFF}, {1, 0x4000, 0xFFFF, 0xFFFF}, {0, 0, 0xFFFF, 0}},
		fonttest.AATLookup6(map[int]int{1: 8}))
	g := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 1, Body: body}))
	if got, _ := shapeIDs(t, g, "AB"); !reflect.DeepEqual(got, []GlyphID{8, 2}) {
		t.Errorf("dontAdvance AB: %v", got)
	}
}

func TestMorxInsertion(t *testing.T) {
	// A inserts glyphs 9 and 10 after itself (count 2, current index 0).
	after := fonttest.MorxInsertion(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1}},
		[][]int{{0, 0, 0xFFFF, 0xFFFF}, {0, 2 << 5, 0, 0xFFFF}},
		[]int{9, 10})
	f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 5, Body: after}))
	got, cl := shapeIDs(t, f, "AB")
	if !reflect.DeepEqual(got, []GlyphID{1, 9, 10, 2}) || !reflect.DeepEqual(cl, []int{0, 0, 0, 1}) {
		t.Errorf("after: %v %v", got, cl)
	}
	before := fonttest.MorxInsertion(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1}},
		[][]int{{0, 0, 0xFFFF, 0xFFFF}, {0, 2<<5 | 0x0800, 0, 0xFFFF}},
		[]int{9, 10})
	f = morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 5, Body: before}))
	got, cl = shapeIDs(t, f, "AB")
	if !reflect.DeepEqual(got, []GlyphID{9, 10, 1, 2}) || !reflect.DeepEqual(cl, []int{0, 0, 0, 1}) {
		t.Errorf("before: %v %v", got, cl)
	}
	// A sets the mark; at B one glyph is inserted after the marked glyph.
	marked := fonttest.MorxInsertion(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1, 0}, {0, 0, 0, 0, 0, 2}},
		[][]int{{0, 0, 0xFFFF, 0xFFFF}, {1, 0x8000, 0xFFFF, 0xFFFF}, {0, 1, 0xFFFF, 0}},
		[]int{9})
	f = morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 5, Body: marked}))
	got, _ = shapeIDs(t, f, "ABC")
	if !reflect.DeepEqual(got, []GlyphID{1, 9, 2, 3}) {
		t.Errorf("marked: %v", got)
	}
}

func TestMorxChainSelection(t *testing.T) {
	sub := func(l []byte, cov, flags uint32) fonttest.MorxSubtable {
		return fonttest.MorxSubtable{Kind: 4, Coverage: cov, Flags: flags, Body: l}
	}
	// Chain default flags 1: the subtable with flag 2 is off, the vertical one never runs.
	f := morxFont(t, fonttest.Morx(1,
		sub(fonttest.AATLookup6(map[int]int{1: 5}), 0, 1),
		sub(fonttest.AATLookup6(map[int]int{2: 6}), 0, 2),
		sub(fonttest.AATLookup6(map[int]int{3: 7}), 0x80000000, 1),
	))
	if got, _ := shapeIDs(t, f, "ABC"); !reflect.DeepEqual(got, []GlyphID{5, 2, 3}) {
		t.Errorf("selection: %v", got)
	}
	// Two chains both run, in order: the second sees the first's output.
	g := morxFont(t, fonttest.MorxChains([]uint32{1, 1}, [][]fonttest.MorxSubtable{
		{sub(fonttest.AATLookup6(map[int]int{1: 5}), 0, 1)},
		{sub(fonttest.AATLookup6(map[int]int{5: 6}), 0, 1)},
	}))
	if got, _ := shapeIDs(t, g, "A"); !reflect.DeepEqual(got, []GlyphID{6}) {
		t.Errorf("chains: %v", got)
	}
}

func TestMorxHostile(t *testing.T) {
	// A state that never advances ends by the transition budget.
	loop := fonttest.MorxContextual(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1}},
		[][]int{{0, 0, 0xFFFF, 0xFFFF}, {0, 0x4000, 0xFFFF, 0xFFFF}},
		fonttest.AATLookup6(map[int]int{1: 6}))
	f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 1, Body: loop}))
	if got, _ := shapeIDs(t, f, "AAAA"); len(got) != 4 {
		t.Errorf("loop: %v", got)
	}
	// Every truncation and every byte flip of a table that uses all subtable
	// types reads without panic.
	comps := make([]int, 12)
	subs := []fonttest.MorxSubtable{
		{Kind: 4, Body: fonttest.AATLookup2(fonttest.AATSegment{First: 1, Last: 3, Value: 5})},
		{Kind: 2, Body: fonttest.MorxLigature(nCls, letterClasses(), [][]int{{0, 0, 0, 0, 1, 0}, {0, 0, 0, 0, 0, 2}}, [][]int{{0, 0, 0}, {1, 0x8000, 0}, {0, 0xA000, 0}}, []uint32{0, 0xC0000000}, comps, []int{0, 9})},
		{Kind: 0, Body: fonttest.MorxRearrangement(nCls, letterClasses(), [][]int{{0, 0, 0, 0, 1}, {0, 0, 0, 0, 0, 2}}, [][]int{{0, 0}, {1, 0xA000 | 15}, {0, 0x2000 | 15}})},
		{Kind: 5, Body: fonttest.MorxInsertion(nCls, letterClasses(), [][]int{{0, 0, 0, 0, 1}}, [][]int{{0, 0, 0xFFFF, 0xFFFF}, {0, 0x0C00 | 3<<5 | 3, 0, 0}}, []int{9, 10, 1})},
		{Kind: 1, Body: loop},
	}
	tbl := fonttest.Morx(1, subs...)
	for n := 0; n <= len(tbl); n++ {
		for _, flip := range []int{-1, 0, 1} {
			data := append([]byte(nil), tbl[:n]...)
			if flip >= 0 && n > 0 {
				data[n-1] ^= byte(0x80 >> uint(flip)) // flip a bit of the last byte
			}
			g := mustParse(t, fonttest.With(fonttest.Cover("ABCDEFGHIJ"), fonttest.Table{Tag: "morx", Data: data}))
			shapeIDs(t, g, "ABABCDEAB")
		}
	}
}

func FuzzMorx(f *testing.F) {
	f.Add(fonttest.Morx(1, fonttest.MorxSubtable{Kind: 4, Body: fonttest.AATLookup6(map[int]int{1: 5})}))
	f.Add(fonttest.Morx(1, fonttest.MorxSubtable{Kind: 5, Body: fonttest.MorxInsertion(nCls, letterClasses(), [][]int{{0, 0, 0, 0, 1}}, [][]int{{0, 0, 0xFFFF, 0xFFFF}, {0, 2 << 5, 0, 0xFFFF}}, []int{9, 10})}))
	f.Add(fonttest.Morx(1, fonttest.MorxSubtable{Kind: 0, Body: fonttest.MorxRearrangement(nCls, letterClasses(), [][]int{{0, 0, 0, 0, 1}, {0, 0, 0, 0, 0, 2}}, [][]int{{0, 0}, {1, 0xA000 | 15}, {0, 0x2000 | 15}})}))
	font := fonttest.Cover("ABCDEFGHIJ")
	f.Fuzz(func(t *testing.T, morx []byte) {
		face, err := Parse(fonttest.With(font, fonttest.Table{Tag: "morx", Data: morx}))
		if err != nil {
			return
		}
		r1, err := Shape("ABCABCDEFGHIJAB", face)
		if err != nil {
			return
		}
		if len(r1.Glyphs) > 1<<17 {
			t.Fatalf("run grew to %d glyphs", len(r1.Glyphs))
		}
		r2, _ := Shape("ABCABCDEFGHIJAB", face)
		if !reflect.DeepEqual(r1.Glyphs, r2.Glyphs) || !reflect.DeepEqual(r1.Clusters, r2.Clusters) {
			t.Fatal("shaping is not deterministic")
		}
		for i := 1; i < len(r1.Clusters); i++ {
			if r1.Clusters[i] < r1.Clusters[i-1] {
				t.Fatalf("clusters not monotone: %v", r1.Clusters)
			}
		}
	})
}
