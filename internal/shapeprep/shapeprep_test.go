package shapeprep

import (
	"slices"
	"testing"
)

func covering(rs ...rune) func(rune) bool {
	return func(r rune) bool { return slices.Contains(rs, r) }
}

func TestNormalizeShaping(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		mode    NormMode
		covers  func(rune) bool
		hebrew  bool
		want    string
		wantIdx []int32
	}{
		// The font lacks s with comma below but has s and the comma: the pieces.
		{"s-comma-below falls back", "\u0219", NormCompose, covering('s', 0x326), false, "s\u0326", []int32{0, 0}},
		// The font has the composed letter: kept.
		{"s-comma-below covered", "\u0219", NormCompose, covering(0x219, 's', 0x326), false, "\u0219", []int32{0}},
		// Neither the letter nor the mark: kept, to draw the missing glyph for the whole.
		{"nothing covered", "\u0219", NormCompose, covering('s'), false, "\u0219", []int32{0}},
		// Decomposed input recomposes when the font has the composite.
		{"recompose", "e\u0301", NormCompose, covering('e', 0x301, 0xE9), false, "\u00e9", []int32{0}},
		{"no composite glyph", "e\u0301", NormCompose, covering('e', 0x301), false, "e\u0301", []int32{0, 1}},
		// Marks are put in canonical order: below (220) before above (230).
		{"mark order", "a\u0301\u0323", NormDecompose, nil, false, "a\u0323\u0301", []int32{0, 2, 1}},
		// The dot below is blocked from composing past nothing, but the acute composes
		// with a after reordering when the font has the result.
		{"compose after reorder", "a\u0301\u0323", NormCompose, covering('a', 0x301, 0x323, 0xE1), false, "\u00e1\u0323", []int32{0, 2}},
		{"hangul decompose", "\uAC01", NormDecompose, nil, false, "\u1100\u1161\u11A8", []int32{0, 0, 0}},
		{"hangul compose", "\u1100\u1161\u11A8", NormCompose, nil, false, "\uAC01", []int32{0}},
		{"hebrew presentation form", "\u05E9\u05C1", NormCompose, covering(0x5E9, 0x5C1, 0xFB2A), true, "\uFB2A", []int32{0}},
		{"hebrew off", "\u05E9\u05C1", NormCompose, covering(0x5E9, 0x5C1, 0xFB2A), false, "\u05E9\u05C1", []int32{0, 1}},
		{"none", "\u0219a", NormNone, nil, false, "\u0219a", []int32{0, 1}},
		{"ascii untouched", "Hi!", NormCompose, nil, false, "Hi!", []int32{0, 1, 2}},
	}
	for _, c := range cases {
		n := Normalizer{Covers: c.covers, Mode: c.mode, Hebrew: c.hebrew}
		got, idx := n.Normalize(nil, []int32{}, []rune(c.in))
		if string(got) != c.want || !slices.Equal(idx, c.wantIdx) {
			t.Errorf("%s: %U %v, want %U %v", c.name, got, idx, []rune(c.want), c.wantIdx)
		}
		// Without an index slice the text is the same.
		got2, idx2 := n.Normalize(nil, nil, []rune(c.in))
		if string(got2) != c.want || idx2 != nil {
			t.Errorf("%s: without index: %U", c.name, got2)
		}
	}
}

func TestDecomposeOne(t *testing.T) {
	if a, b, ok := DecomposeOne(0x1E69); !ok || a != 0x1E63 || b != 0x307 { // s with dot below and dot above
		t.Errorf("U+1E69 = %U %U %v", a, b, ok)
	}
	if got := AppendDecomposed(nil, 0x1E69); string(got) != "s\u0323\u0307" {
		t.Errorf("full decomposition = %U", got)
	}
	if _, _, ok := DecomposeOne('a'); ok {
		t.Error("a has no decomposition")
	}
	// A singleton: ANGSTROM SIGN maps to A WITH RING ABOVE.
	if a, b, ok := DecomposeOne(0x212B); !ok || a != 0xC5 || b != 0 {
		t.Errorf("U+212B = %U %U %v", a, b, ok)
	}
}

func TestJoiningForms(t *testing.T) {
	const (
		beh, alef, fatha, zwj, zwnj   = 0x628, 0x627, 0x64E, 0x200D, 0x200C
		dalath, he, alaph, beth, lamd = 0x715, 0x717, 0x710, 0x712, 0x71F
	)
	cases := []struct {
		name string
		in   []rune
		want []JoinForm
	}{
		{"dual joining run", []rune{beh, beh, beh}, []JoinForm{FormInit, FormMedi, FormFina}},
		{"alef joins back only", []rune{beh, alef, beh}, []JoinForm{FormInit, FormFina, FormIsol}},
		{"lone", []rune{beh}, []JoinForm{FormIsol}},
		{"alef then beh", []rune{alef, beh}, []JoinForm{FormIsol, FormIsol}},
		{"transparent mark skipped", []rune{beh, fatha, beh}, []JoinForm{FormInit, FormNone, FormFina}},
		{"mark at start", []rune{fatha, beh}, []JoinForm{FormNone, FormIsol}},
		{"zwj joins", []rune{beh, zwj}, []JoinForm{FormInit, FormNone}},
		{"zwj before", []rune{zwj, beh}, []JoinForm{FormNone, FormFina}},
		{"zwnj blocks", []rune{beh, zwnj, beh}, []JoinForm{FormIsol, FormNone, FormIsol}},
		{"space blocks", []rune{beh, ' ', beh}, []JoinForm{FormIsol, FormNone, FormIsol}},
		{"alaph after dalath", []rune{dalath, alaph}, []JoinForm{FormIsol, FormFin3}},
		{"alaph after he", []rune{he, alaph}, []JoinForm{FormIsol, FormFin2}},
		{"alaph after beth joins", []rune{beth, alaph}, []JoinForm{FormInit, FormFina}},
		{"alaph alone", []rune{alaph}, []JoinForm{FormIsol}},
		{"alaph after space", []rune{' ', alaph}, []JoinForm{FormNone, FormIsol}},
		{"lamadh alaph", []rune{lamd, alaph}, []JoinForm{FormInit, FormFina}},
		// An Alaph that is not last does not end the word: joined to the letter
		// before it, it takes the medial form; after one that does not join, it
		// is isolated.
		{"alaph medial after beth", []rune{beth, alaph, beth}, []JoinForm{FormInit, FormMed2, FormIsol}},
		{"alaph before alaph", []rune{beth, alaph, alaph}, []JoinForm{FormInit, FormMed2, FormFin2}},
		{"alaph medial after dalath", []rune{dalath, alaph, beth}, []JoinForm{FormIsol, FormIsol, FormIsol}},
		{"alaph medial after he", []rune{he, alaph, beth}, []JoinForm{FormIsol, FormIsol, FormIsol}},
		{"alaph before zwj", []rune{beth, alaph, zwj}, []JoinForm{FormInit, FormMed2, FormNone}},
		{"alaph before space", []rune{beth, alaph, ' '}, []JoinForm{FormInit, FormFina, FormNone}},
	}
	for _, c := range cases {
		got := JoiningForms([]JoinForm{FormMedi}[:0], c.in)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// Appends after existing content.
	got := JoiningForms([]JoinForm{FormInit}, []rune{beh})
	if !slices.Equal(got, []JoinForm{FormInit, FormIsol}) {
		t.Errorf("append: %v", got)
	}
}

func TestThaiLaoPrepare(t *testing.T) {
	cases := []struct {
		in, want string
		idx      []int32
	}{
		{"\u0E01\u0E33", "\u0E01\u0E4D\u0E32", []int32{0, 1, 1}},
		// Tone mark before AM: the nikhahit goes under it.
		{"\u0E01\u0E48\u0E33", "\u0E01\u0E4D\u0E48\u0E32", []int32{0, 2, 1, 2}},
		{"\u0E01\u0E48\u0E49\u0E33", "\u0E01\u0E4D\u0E48\u0E49\u0E32", []int32{0, 3, 1, 2, 3}},
		{"\u0E81\u0EC9\u0EB3", "\u0E81\u0ECD\u0EC9\u0EB2", []int32{0, 2, 1, 2}},
		{"\u0E01\u0E32", "\u0E01\u0E32", []int32{0, 1}},
	}
	for _, c := range cases {
		got, idx := ThaiLaoPrepare(nil, []int32{}, []rune(c.in))
		if string(got) != c.want || !slices.Equal(idx, c.idx) {
			t.Errorf("%U: %U %v, want %U %v", []rune(c.in), got, idx, []rune(c.want), c.idx)
		}
	}
	// A tone mark from an earlier call is not touched.
	got, _ := ThaiLaoPrepare([]rune{0x0E48}, nil, []rune{0x0E33})
	if string(got) != "\u0E48\u0E4D\u0E32" {
		t.Errorf("earlier output moved: %U", got)
	}
}

func sylls(s ...Syllable) []Syllable { return s }

func TestIndicSyllables(t *testing.T) {
	const (
		ka, kha, ssa, ra, halant, aa, i, nukta, anusvara, visarga = 0x915, 0x916, 0x937, 0x930, 0x94D, 0x93E, 0x93F, 0x93C, 0x902, 0x903
		a, nbsp, zwnj, zwj                                        = 0x905, 0xA0, 0x200C, 0x200D
	)
	cases := []struct {
		name string
		in   []rune
		want []Syllable
	}{
		{"conjunct", []rune{ka, halant, ssa}, sylls(Syllable{0, 3, KindConsonant})},
		{"reph", []rune{ra, halant, ka, i}, sylls(Syllable{0, 4, KindConsonant})},
		{"matra and modifier", []rune{ka, aa, anusvara, visarga}, sylls(Syllable{0, 4, KindConsonant})},
		{"nukta", []rune{ka, nukta, halant, kha}, sylls(Syllable{0, 4, KindConsonant})},
		{"degenerate, ends in halant", []rune{ka, halant}, sylls(Syllable{0, 2, KindConsonant})},
		{"two syllables", []rune{ka, kha, i}, sylls(Syllable{0, 1, KindConsonant}, Syllable{1, 3, KindConsonant})},
		{"zwj half form", []rune{ka, halant, zwj, kha}, sylls(Syllable{0, 4, KindConsonant})},
		{"zwnj inside a conjunct", []rune{ka, halant, zwnj, kha}, sylls(Syllable{0, 4, KindConsonant})},
		{"vowel based", []rune{a, anusvara}, sylls(Syllable{0, 2, KindVowel})},
		{"ra halant vowel", []rune{ra, halant, a}, sylls(Syllable{0, 3, KindVowel})},
		{"stand alone", []rune{nbsp, i}, sylls(Syllable{0, 2, KindStandalone})},
		{"matra alone is broken", []rune{i}, sylls(Syllable{0, 1, KindBroken})},
		{"matra after halant ending is broken", []rune{ka, halant, aa}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindBroken})},
		{"broken after space", []rune{' ', i}, sylls(Syllable{0, 1, KindNonCluster}, Syllable{1, 2, KindBroken})},
		{"lone halant", []rune{halant}, sylls(Syllable{0, 1, KindBroken})},
		{"lone joiner", []rune{zwj}, sylls(Syllable{0, 1, KindNonCluster})},
		{"latin", []rune("ab"), sylls(Syllable{0, 1, KindNonCluster}, Syllable{1, 2, KindNonCluster})},
		{"digits are not syllable parts", []rune{ka, 0x966}, sylls(Syllable{0, 1, KindConsonant}, Syllable{1, 2, KindNonCluster})},
		{"empty", nil, nil},
	}
	var an IndicAnalyzer
	for _, c := range cases {
		cats, pos, got := an.Analyze(c.in)
		if len(cats) != len(c.in) || len(pos) != len(c.in) {
			t.Fatalf("%s: %d cats, %d positions for %d characters", c.name, len(cats), len(pos), len(c.in))
		}
		if !slices.Equal(got, c.want) && !(len(got) == 0 && len(c.want) == 0) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	cats, pos, _ := an.Analyze([]rune{ra, halant, ka, i, aa})
	wantCats := []IndicCat{IndicRa, IndicHalant, IndicConsonant, IndicMatra, IndicMatra}
	wantPos := []Position{PosNone, PosBelow, PosNone, PosPre, PosPost}
	if !slices.Equal(cats, wantCats) || !slices.Equal(pos, wantPos) {
		t.Errorf("categories %v positions %v", cats, pos)
	}
}

func TestMyanmarSyllables(t *testing.T) {
	cases := []struct {
		name string
		in   []rune
		want []Syllable
	}{
		// The kinzi (nga, asat, virama) belongs to the syllable of the consonant after it.
		{"kinzi", []rune{0x1004, 0x103A, 0x1039, 0x1000}, sylls(Syllable{0, 4, KindConsonant})},
		{"kinzi vowel", []rune{0x1004, 0x103A, 0x1039, 0x1000, 0x102D}, sylls(Syllable{0, 5, KindConsonant})},
		{"kinzi medial", []rune{0x1004, 0x103A, 0x1039, 0x1001, 0x103B}, sylls(Syllable{0, 5, KindConsonant})},
		// A kinzi without a consonant gets a dotted circle.
		{"kinzi without consonant", []rune{0x1004, 0x103A, 0x1039}, sylls(Syllable{0, 3, KindBroken})},
		{"nga with asat is no kinzi", []rune{0x1004, 0x103A, 0x1005}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindConsonant})},
		// The medial ra comes before the pre-base vowel in a well-formed syllable.
		{"medial ra and e", []rune{0x1000, 0x103C, 0x1031, 0x102C}, sylls(Syllable{0, 4, KindConsonant})},
		// A medial after the vowel is out of order: a broken syllable of its own.
		{"medial ya after e", []rune{0x1000, 0x1031, 0x103B}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindBroken})},
		{"medials in order", []rune{0x1000, 0x103B, 0x103D, 0x103E}, sylls(Syllable{0, 4, KindConsonant})},
		{"stacked", []rune{0x1000, 0x1039, 0x1000}, sylls(Syllable{0, 3, KindConsonant})},
		{"zwnj stands apart", []rune{0x1000, 0x200C, 0x1031}, sylls(Syllable{0, 1, KindConsonant}, Syllable{1, 2, KindNonCluster}, Syllable{2, 3, KindBroken})},
		{"zwj joins the cluster", []rune{0x1000, 0x200D, 0x1031}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindBroken})},
		// A halant before WA, the independent vowel U+1025 or U+104E ends the cluster; before other consonants it stacks.
		{"halant before wa", []rune{0x1000, 0x1039, 0x101D}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindConsonant})},
		{"lone marks", []rune{0x103A}, sylls(Syllable{0, 1, KindBroken})},
		{"lone virama", []rune{0x1039}, sylls(Syllable{0, 1, KindBroken})},
		{"digits are single", []rune{0x1040, 0x1041, 0x1042}, sylls(Syllable{0, 1, KindNonCluster}, Syllable{1, 2, KindConsonant}, Syllable{2, 3, KindConsonant})},
		{"punctuation", []rune{0x104A, 0x1000, 0x104B}, sylls(Syllable{0, 1, KindNonCluster}, Syllable{1, 2, KindConsonant}, Syllable{2, 3, KindNonCluster})},
		{"words", []rune{0x1015, 0x103C, 0x100A, 0x103A, 0x1011, 0x1031, 0x102C}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 4, KindConsonant}, Syllable{4, 7, KindConsonant})},
	}
	var an MyanmarAnalyzer
	for _, c := range cases {
		_, _, got := an.Analyze(c.in)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestKhmerSyllables(t *testing.T) {
	cases := []struct {
		name string
		in   []rune
		want []Syllable
	}{
		{"subscript and vowel", []rune{0x1780, 0x17D2, 0x179A, 0x17B6}, sylls(Syllable{0, 4, KindConsonant})},
		{"two subscripts", []rune{0x1780, 0x17D2, 0x1780, 0x17D2, 0x1780}, sylls(Syllable{0, 5, KindConsonant})},
		{"pre vowel then next", []rune{0x1791, 0x17C1, 0x179F}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindConsonant})},
		{"register shifter after the base", []rune{0x1780, 0x17C9, 0x17B6}, sylls(Syllable{0, 3, KindConsonant})},
		// A register shifter after a vowel is out of order: broken.
		{"register shifter after vowel", []rune{0x1780, 0x17BB, 0x17C9}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindBroken})},
		{"robat", []rune{0x1780, 0x17CC, 0x17B6}, sylls(Syllable{0, 3, KindConsonant})},
		{"coeng zwnj", []rune{0x1780, 0x17D2, 0x200C, 0x1781}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindNonCluster}, Syllable{3, 4, KindConsonant})},
		{"coeng zwj", []rune{0x1780, 0x17D2, 0x200D, 0x1781}, sylls(Syllable{0, 3, KindConsonant}, Syllable{3, 4, KindConsonant})},
		{"lone vowel sign", []rune{0x17B6}, sylls(Syllable{0, 1, KindBroken})},
		{"lone coeng", []rune{0x17D2}, sylls(Syllable{0, 1, KindBroken})},
		{"coeng consonant without base", []rune{0x17D2, 0x1780}, sylls(Syllable{0, 2, KindBroken})},
		{"lone shifter", []rune{0x17C9}, sylls(Syllable{0, 1, KindBroken})},
		{"digits", []rune{0x17E0, 0x17E1}, sylls(Syllable{0, 1, KindConsonant}, Syllable{1, 2, KindConsonant})},
		{"nikahit reahmuk", []rune{0x1780, 0x17C6, 0x1780, 0x17C7}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 4, KindConsonant})},
		{"punctuation", []rune{0x17D4, ' ', 0x1780}, sylls(Syllable{0, 1, KindNonCluster}, Syllable{1, 2, KindNonCluster}, Syllable{2, 3, KindConsonant})},
	}
	var an KhmerAnalyzer
	for _, c := range cases {
		_, _, got := an.Analyze(c.in)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestUSESyllables(t *testing.T) {
	// Javanese: ka, pangkon, ka; cecak after layar is out of order.
	const (
		ka, pangkon, cakra, pengkal, layar, cecak, taling = 0xA98F, 0xA9C0, 0xA9BF, 0xA9BE, 0xA982, 0xA981, 0xA9BA
	)
	cases := []struct {
		name string
		in   []rune
		want []Syllable
	}{
		{"base", []rune{ka}, sylls(Syllable{0, 1, KindConsonant})},
		{"stack with pangkon", []rune{ka, pangkon, ka}, sylls(Syllable{0, 3, KindConsonant})},
		{"base medial vowel final", []rune{ka, cakra, taling, layar}, sylls(Syllable{0, 4, KindConsonant})},
		// A sign after a final out of order starts a broken cluster.
		{"cecak after layar", []rune{ka, layar, cecak}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindBroken})},
		{"cakra after pengkal", []rune{ka, pengkal, cakra}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindBroken})},
		{"mark alone", []rune{taling}, sylls(Syllable{0, 1, KindBroken})},
		{"marks after a missing base share its dotted circle", []rune{taling, layar}, sylls(Syllable{0, 2, KindBroken})},
		{"out of order mark starts a new broken cluster", []rune{layar, cecak}, sylls(Syllable{0, 1, KindBroken}, Syllable{1, 2, KindBroken})},
		{"virama ends the cluster", []rune{ka, pangkon, ' '}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindNonCluster})},
		{"dotted circle is a base", []rune{0x25CC, taling}, sylls(Syllable{0, 2, KindConsonant})},
		{"space and punctuation", []rune{' ', 0xA9C1}, sylls(Syllable{0, 1, KindNonCluster}, Syllable{1, 2, KindNonCluster})},
		{"zwnj after virama", []rune{ka, pangkon, 0x200C, ka}, sylls(Syllable{0, 3, KindConsonant}, Syllable{3, 4, KindConsonant})},
		{"zwj after virama", []rune{ka, pangkon, 0x200D, ka}, sylls(Syllable{0, 3, KindConsonant}, Syllable{3, 4, KindConsonant})},
		{"variation selector", []rune{ka, 0xFE00}, sylls(Syllable{0, 2, KindConsonant})},
		{"digits are bases", []rune{0xA9D0, 0xA9D1}, sylls(Syllable{0, 1, KindConsonant}, Syllable{1, 2, KindConsonant})},
	}
	var an USEAnalyzer
	for _, c := range cases {
		cats, got := an.Analyze(c.in)
		if len(cats) != len(c.in) {
			t.Fatalf("%s: %d cats", c.name, len(cats))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if c := UseCategory(0xA9C0); c != UseH {
		t.Errorf("pangkon = %d", c)
	}
	if c := UseCategory(0xA9BA); c != UseVPre {
		t.Errorf("taling = %d", c)
	}
}

func TestTibetanSyllables(t *testing.T) {
	cases := []struct {
		name string
		in   []rune
		want []Syllable
	}{
		{"stack", []rune{0x0F66, 0x0F92, 0x0FB2, 0x0F72}, sylls(Syllable{0, 4, KindConsonant})},
		{"two stacks", []rune{0x0F40, 0x0F72, 0x0F42}, sylls(Syllable{0, 2, KindConsonant}, Syllable{2, 3, KindConsonant})},
		{"digit", []rune{0x0F21, 0x0F3E}, sylls(Syllable{0, 2, KindNumber})},
		{"tsheg", []rune{0x0F40, 0x0F0B, 0x0F40}, sylls(Syllable{0, 1, KindConsonant}, Syllable{1, 2, KindNonCluster}, Syllable{2, 3, KindConsonant})},
		{"lone vowel", []rune{0x0F72}, sylls(Syllable{0, 1, KindBroken})},
		{"on dotted circle", []rune{0x25CC, 0x0F72}, sylls(Syllable{0, 2, KindStandalone})},
	}
	var an TibetanAnalyzer
	for _, c := range cases {
		_, _, got := an.Analyze(c.in)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSyllablesTile(t *testing.T) {
	// The analysers' output tiles the input for any mix of categories.
	text := []rune("\u0915\u094D\u0937 \u1000\u103A\u1039\u1001\u1031 \u1780\u17D2\u179A\u17B6 \u0F40\u0F72 \uA98F\uA9C0\u200C a\u200D")
	var ind IndicAnalyzer
	var khm KhmerAnalyzer
	var mym MyanmarAnalyzer
	var tib TibetanAnalyzer
	var use USEAnalyzer
	_, _, s1 := ind.Analyze(text)
	_, _, s2 := khm.Analyze(text)
	_, _, s3 := mym.Analyze(text)
	_, _, s4 := tib.Analyze(text)
	_, s5 := use.Analyze(text)
	for i, s := range [][]Syllable{s1, s2, s3, s4, s5} {
		if err := checkTiling(s, len(text)); err != "" {
			t.Errorf("analyser %d: %s", i, err)
		}
	}
}

func checkTiling(s []Syllable, n int) string {
	pos := 0
	for _, x := range s {
		if x.Start != pos || x.End <= x.Start {
			return "gap, overlap or empty syllable"
		}
		pos = x.End
	}
	if pos != n {
		return "does not cover the text"
	}
	return ""
}

// Tatweel is Join_Causing, but a printing character: like a Dual_Joining
// letter it takes the initial, medial and final forms of its neighbours.
func TestJoiningFormsTatweel(t *testing.T) {
	cases := []struct {
		text string
		want []JoinForm
	}{
		{"\u0640\u0628", []JoinForm{FormInit, FormFina}},
		{"\u0628\u0640\u0628", []JoinForm{FormInit, FormMedi, FormFina}},
		{"\u0628\u0640", []JoinForm{FormInit, FormFina}},
		{"\u0640", []JoinForm{FormIsol}},
		{"\u0628\u200d", []JoinForm{FormInit, FormNone}},
	}
	for _, c := range cases {
		got := JoiningForms(nil, []rune(c.text))
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: %v, want %v", c.text, got, c.want)
		}
	}
}
