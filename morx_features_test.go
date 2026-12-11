package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

func noncontextual(m map[int]int, flags uint32) fonttest.MorxSubtable {
	return fonttest.MorxSubtable{Kind: 4, Flags: flags, Body: fonttest.AATLookup6(m)}
}

func mustFeat(t *testing.T, s string) Feature {
	t.Helper()
	f, err := ParseFeature(s)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Requested features switch subtables on and off through the chain's feature
// table: the chain's defaults decide whatever is not asked for.
func TestMorxUserFeatures(t *testing.T) {
	all := uint32(0xFFFFFFFF)
	table := fonttest.MorxFeatured(0x1, []fonttest.MorxFeature{
		{Type: 1, Selector: 2, Enable: 0x1, Disable: all},         // common ligatures on
		{Type: 1, Selector: 3, Enable: 0, Disable: ^uint32(0x1)},  // common ligatures off
		{Type: 37, Selector: 1, Enable: 0x2, Disable: all},        // lower case small caps
		{Type: 37, Selector: 3, Enable: 0, Disable: ^uint32(0x2)}, // the type's default selector
		{Type: 35, Selector: 6, Enable: 0x4, Disable: all},        // stylistic set 3
		{Type: 21, Selector: 0, Enable: 0x8, Disable: all},        // lower case numbers (old-style)
	},
		noncontextual(map[int]int{1: 5}, 0x1), // A -> 5 while common ligatures are on
		noncontextual(map[int]int{2: 6}, 0x2), // B -> 6 for small caps
		noncontextual(map[int]int{3: 7}, 0x4), // C -> 7 for ss03
		noncontextual(map[int]int{4: 8}, 0x8), // D -> 8 for onum
	)
	feat := fonttest.Feat(fonttest.FeatType{Type: 37, Exclusive: true, Default: 0, Selectors: []uint16{3, 0, 1}})
	for _, withFeat := range []bool{false, true} {
		tabs := []fonttest.Table{{Tag: "morx", Data: table}}
		if withFeat {
			tabs = append(tabs, fonttest.Table{Tag: "feat", Data: feat})
		}
		f := mustParse(t, fonttest.With(fonttest.Cover("ABCDEFGHIJ"), tabs...))
		cases := []struct {
			name string
			feat []string
			want []GlyphID
		}{
			{"defaults", nil, []GlyphID{5, 2, 3, 4}},
			{"liga off", []string{"-liga"}, []GlyphID{1, 2, 3, 4}},
			{"liga on", []string{"liga"}, []GlyphID{5, 2, 3, 4}},
			{"last setting wins", []string{"-liga", "liga"}, []GlyphID{5, 2, 3, 4}},
			{"last setting wins off", []string{"liga", "-liga"}, []GlyphID{1, 2, 3, 4}},
			{"smcp", []string{"smcp"}, []GlyphID{5, 6, 3, 4}},
			{"ss03", []string{"ss03"}, []GlyphID{5, 2, 7, 4}},
			{"onum", []string{"onum"}, []GlyphID{5, 2, 3, 8}},
			{"several", []string{"-liga", "smcp", "ss03", "onum"}, []GlyphID{1, 6, 7, 8}},
			{"unknown tag", []string{"zzzz", "kern"}, []GlyphID{5, 2, 3, 4}},
		}
		for _, c := range cases {
			var fs []Feature
			for _, s := range c.feat {
				fs = append(fs, mustFeat(t, s))
			}
			r, err := Shape("ABCD", f, WithFeatures(fs...))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(r.Glyphs, c.want) {
				t.Errorf("feat=%v %s: %v, want %v", withFeat, c.name, r.Glyphs, c.want)
			}
		}
	}
}

// Switching off a feature of an exclusive type asks for the default selector
// the font's feat table names, which only a table with that entry can honour.
func TestMorxExclusiveOffUsesFeatDefault(t *testing.T) {
	all := uint32(0xFFFFFFFF)
	// Small caps are on by default; selector 3 of type 37 turns them off.
	table := fonttest.MorxFeatured(0x3, []fonttest.MorxFeature{
		{Type: 37, Selector: 3, Enable: 0, Disable: ^uint32(0x2)},
		{Type: 37, Selector: 1, Enable: 0x2, Disable: all},
	}, noncontextual(map[int]int{2: 6}, 0x2))
	feat := fonttest.Feat(fonttest.FeatType{Type: 37, Exclusive: true, Default: 0, Selectors: []uint16{3, 1}})
	f := mustParse(t, fonttest.With(fonttest.Cover("AB"),
		fonttest.Table{Tag: "morx", Data: table}, fonttest.Table{Tag: "feat", Data: feat}))
	r, err := Shape("AB", f, WithFeatures(mustFeat(t, "-smcp")))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(r.Glyphs, []GlyphID{1, 2}) {
		t.Errorf("-smcp: %v, want small caps off", r.Glyphs)
	}
	r, _ = Shape("AB", f)
	if !reflect.DeepEqual(r.Glyphs, []GlyphID{1, 6}) {
		t.Errorf("default: %v, want small caps on", r.Glyphs)
	}
}

// A subtable processes the glyphs in layout order, which is the reverse of
// the text in a right-to-left run, unless its coverage asks for logical
// order.
func TestMorxLogicalOrder(t *testing.T) {
	comps := make([]int, 12)
	comps[1], comps[2] = 1, 0
	// Forms a ligature (glyph 9) of glyph 1 followed by glyph 2.
	body := fonttest.MorxLigature(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1, 0}, {0, 0, 0, 0, 0, 2}},
		[][]int{{0, 0, 0}, {1, 0x8000, 0}, {0, 0xA000, 0}},
		[]uint32{0x00000000, 0xC0000000}, comps, []int{0, 9})
	face := func(coverage uint32) *Face {
		m := fonttest.Morx(1, fonttest.MorxSubtable{Kind: 2, Coverage: coverage, Body: body})
		return mustParse(t, fonttest.With(fonttest.Cover("\u05d0\u05d1"), fonttest.Table{Tag: "morx", Data: m}))
	}
	glyphs := func(f *Face, text string) []GlyphID {
		r, err := Shape(text, f)
		if err != nil {
			t.Fatal(err)
		}
		if r.Direction != DirectionRTL {
			t.Fatalf("%q is shaped %v", text, r.Direction)
		}
		return r.Glyphs
	}
	// Glyphs of a right-to-left run come out in display order.
	layout, logical := face(0), face(0x10000000)
	if got := glyphs(layout, "\u05d0\u05d1"); !reflect.DeepEqual(got, []GlyphID{2, 1}) {
		t.Errorf("layout order, text AB: %v, want no ligature", got)
	}
	if got := glyphs(layout, "\u05d1\u05d0"); !reflect.DeepEqual(got, []GlyphID{9}) {
		t.Errorf("layout order, text BA: %v, want the ligature", got)
	}
	if got := glyphs(logical, "\u05d0\u05d1"); !reflect.DeepEqual(got, []GlyphID{9}) {
		t.Errorf("logical order, text AB: %v, want the ligature", got)
	}
	if got := glyphs(logical, "\u05d1\u05d0"); !reflect.DeepEqual(got, []GlyphID{1, 2}) {
		t.Errorf("logical order, text BA: %v, want no ligature", got)
	}
	// In a left-to-right run both orders are the text's.
	for _, cov := range []uint32{0, 0x10000000} {
		m := fonttest.Morx(1, fonttest.MorxSubtable{Kind: 2, Coverage: cov, Body: body})
		f := mustParse(t, fonttest.With(fonttest.Cover("AB"), fonttest.Table{Tag: "morx", Data: m}))
		if got, _ := shapeIDs(t, f, "AB"); !reflect.DeepEqual(got, []GlyphID{9}) {
			t.Errorf("left to right, coverage %#x: %v", cov, got)
		}
	}
}

// Coverage bit 29 marks a subtable that serves horizontal and vertical text.
func TestMorxVerticalCoverage(t *testing.T) {
	sub := func(cov uint32) fonttest.MorxSubtable {
		return fonttest.MorxSubtable{Kind: 4, Coverage: cov, Body: fonttest.AATLookup6(map[int]int{1: 5})}
	}
	for cov, want := range map[uint32]GlyphID{0: 5, 0x80000000: 1, 0xA0000000: 5} {
		f := morxFont(t, fonttest.Morx(1, sub(cov)))
		if got, _ := shapeIDs(t, f, "A"); got[0] != want {
			t.Errorf("coverage %#x: glyph %d, want %d", cov, got[0], want)
		}
	}
}

func FuzzParseFeat(f *testing.F) {
	f.Add(fonttest.Feat(fonttest.FeatType{Type: 37, Exclusive: true, Selectors: []uint16{3, 1}}))
	f.Add([]byte{0, 1, 0, 0, 0xFF, 0xFF, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		a := parseFeat(b)
		if !reflect.DeepEqual(a, parseFeat(b)) {
			t.Fatal("not deterministic")
		}
		var dst = aatRequests(nil, []Feature{{Tag: MakeTag("smcp")}, {Tag: MakeTag("liga"), Value: 1}}, a)
		if len(dst) > maxAATRequests {
			t.Fatal("too many requests")
		}
	})
}

// The morx fuzz table: chains with feature tables of any size, any requests.
func FuzzMorxFeatures(f *testing.F) {
	all := uint32(0xFFFFFFFF)
	f.Add(fonttest.MorxFeatured(1, []fonttest.MorxFeature{{Type: 1, Selector: 3, Disable: all}},
		noncontextual(map[int]int{1: 5}, 1)), true)
	f.Fuzz(func(t *testing.T, b []byte, rtl bool) {
		face, err := Parse(fonttest.With(fonttest.Cover("\u05d0\u05d1ab"), fonttest.Table{Tag: "morx", Data: b}))
		if err != nil {
			return
		}
		opts := []ShapeOption{WithFeatures(Feature{Tag: MakeTag("liga")}, Feature{Tag: MakeTag("ss01"), Value: 1})}
		if rtl {
			opts = append(opts, WithDirection(DirectionRTL))
		}
		r1, e1 := Shape("\u05d0\u05d1ab", face, opts...)
		r2, e2 := Shape("\u05d0\u05d1ab", face, opts...)
		if (e1 == nil) != (e2 == nil) || (e1 == nil && !reflect.DeepEqual(r1.Glyphs, r2.Glyphs)) {
			t.Fatal("not deterministic")
		}
	})
}

func BenchmarkMorxFeatureRequests(b *testing.B) {
	all := uint32(0xFFFFFFFF)
	table := fonttest.MorxFeatured(0x1, []fonttest.MorxFeature{
		{Type: 1, Selector: 3, Disable: ^uint32(1)}, {Type: 37, Selector: 1, Enable: 2, Disable: all},
	}, noncontextual(map[int]int{1: 5}, 1), noncontextual(map[int]int{2: 6}, 2))
	f := mustParse(b, fonttest.With(fonttest.Cover("ABCDEFGHIJ"), fonttest.Table{Tag: "morx", Data: table}))
	s := NewShaper()
	var run Run
	opt := WithFeatures(Feature{Tag: MakeTag("liga")}, Feature{Tag: MakeTag("smcp"), Value: 1})
	b.ReportAllocs()
	for b.Loop() {
		if err := s.Shape(&run, "ABCDABCDABCD", f, opt); err != nil {
			b.Fatal(err)
		}
	}
}
