package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// singleGSUB is a GSUB table whose liga feature replaces glyph from with to.
func singleGSUB(from, to int) []byte {
	sub := join(be16(2, 8, 1, to), be16(1, 1, from))
	return layoutTable(false, []testFeature{{"liga", []int{0}}}, []testLookup{{typ: 1, subs: [][]byte{sub}}})
}

// morxSwap is a morx table that replaces glyph from with to.
func morxSwap(from, to int) []byte {
	return fonttest.Morx(1, fonttest.MorxSubtable{Kind: 4, Body: fonttest.AATLookup6(map[int]int{from: to})})
}

// A face with both GSUB and morx shapes through morx alone.
func TestMorxTakesThePlaceOfGSUB(t *testing.T) {
	base := fonttest.Cover("ABCDEFGHIJ")
	gsub := fonttest.Table{Tag: "GSUB", Data: singleGSUB(1, 7)}
	for _, c := range []struct {
		name string
		morx []byte
		want []GlyphID
	}{
		{"no morx", nil, []GlyphID{7, 2}},
		{"both", morxSwap(2, 5), []GlyphID{1, 5}},
		// A table with no chain that can be read leaves GSUB in charge.
		{"unreadable morx", []byte{0, 2, 0, 0, 0, 0, 0, 1}, []GlyphID{7, 2}},
	} {
		tables := []fonttest.Table{gsub}
		if c.morx != nil {
			tables = append(tables, fonttest.Table{Tag: "morx", Data: c.morx})
		}
		f := mustParse(t, withTables(t, base, tables...))
		if got, _ := shapeIDs(t, f, "AB"); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: glyphs %v, want %v", c.name, got, c.want)
		}
	}
}

// The last action of a ligature stores it even without the store bit: Apple's
// manual says "last" implies storage, and Apple's fonts rely on that.
func TestMorxLigatureLastActionStores(t *testing.T) {
	comps := make([]int, 12)
	comps[1] = 1
	body := fonttest.MorxLigature(nCls, letterClasses(),
		[][]int{{0, 0, 0, 0, 1, 0}, {0, 0, 0, 0, 0, 2}},
		[][]int{{0, 0, 0}, {1, 0x8000, 0}, {0, 0xA000, 0}},
		[]uint32{0, 0x80000000}, comps, []int{0, 9})
	f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 2, Body: body}))
	got, cl := shapeIDs(t, f, "ABC")
	if !reflect.DeepEqual(got, []GlyphID{9, 3}) || !reflect.DeepEqual(cl, []int{0, 2}) {
		t.Errorf("ABC: glyphs %v clusters %v", got, cl)
	}
}

// A lookup that gives glyph 0 asks for no substitution.
func TestMorxLookupZeroKeepsGlyph(t *testing.T) {
	f := morxFont(t, fonttest.Morx(1, fonttest.MorxSubtable{Kind: 4, Body: fonttest.AATLookup0([]int{0, 0, 5})}))
	if got, _ := shapeIDs(t, f, "AB"); !reflect.DeepEqual(got, []GlyphID{1, 5}) {
		t.Errorf("glyphs %v, want [1 5]", got)
	}
}

// On a morx face the text reaches the table as typed: Thai SARA AM is not
// split and a Devanagari vowel sign is not moved before its consonant.
func TestMorxReceivesTextAsTyped(t *testing.T) {
	morx := fonttest.Table{Tag: "morx", Data: morxSwap(100, 101)}
	for _, c := range []struct {
		cover, text string
		plain, aat  []GlyphID
	}{
		// KO KAI, SARA AM; NIKHAHIT and SARA AA are what SARA AM splits into.
		{"\u0e01\u0e33\u0e4d\u0e32", "\u0e01\u0e33", []GlyphID{1, 3, 4}, []GlyphID{1, 2}},
		// KA, VOWEL SIGN I.
		{"\u0915\u093f", "\u0915\u093f", []GlyphID{2, 1}, []GlyphID{1, 2}},
	} {
		plain := mustParse(t, fonttest.Cover(c.cover))
		if got, _ := shapeIDs(t, plain, c.text); !reflect.DeepEqual(got, c.plain) {
			t.Errorf("%+q without morx: %v, want %v", c.text, got, c.plain)
		}
		aat := mustParse(t, withTables(t, fonttest.Cover(c.cover), morx))
		if got, _ := shapeIDs(t, aat, c.text); !reflect.DeepEqual(got, c.aat) {
			t.Errorf("%+q with morx: %v, want %v", c.text, got, c.aat)
		}
	}
}

// Marks of a morx face without GPOS keep the advance the font gives them.
func TestMorxKeepsMarkAdvances(t *testing.T) {
	base := fonttest.Cover("A\u0301")
	for _, aat := range []bool{false, true} {
		data := base
		if aat {
			data = withTables(t, base, fonttest.Table{Tag: "morx", Data: morxSwap(100, 101)})
		}
		f := mustParse(t, data)
		r, err := Shape("A\u0301", f)
		if err != nil || r.Len() != 2 {
			t.Fatal(r, err)
		}
		want := int32(0)
		if aat {
			want = f.Advance(r.Glyphs[1])
			if want == 0 {
				t.Fatal("the test font gives the mark no advance")
			}
		}
		if r.AdvanceX[1] != want || aat && (r.OffsetX[1] != 0 || r.OffsetY[1] != 0) {
			t.Errorf("morx %v: mark advance %d offset %d,%d, want advance %d", aat, r.AdvanceX[1], r.OffsetX[1], r.OffsetY[1], want)
		}
	}
}
