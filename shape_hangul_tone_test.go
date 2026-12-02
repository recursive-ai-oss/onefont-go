package onefont

import (
	"fmt"
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// toneFont has one square glyph per character of toneChars, glyph i+1 for
// toneChars[i], and the dotted circle only when circle is set.
var toneChars = []rune{0x20, 0x61, 0x302e, 0x302f, 0xac00, 0xac01, 0xd55c, 0x1100, 0x1112, 0x1161, 0x11ab, 0x11a8, 0x25cc, 0x3131, 0x1160, 0x115f, 0x200c}

func toneFont(t testing.TB, circle bool) *Face {
	sq := fonttest.Raw.SimpleGlyph([]int{3}, []fonttest.GlyphPoint{{X: 0, Y: 0, On: true}, {X: 10, Y: 0, On: true}, {X: 10, Y: 10, On: true}, {X: 0, Y: 10, On: true}})
	glyphs := [][]byte{nil}
	m := map[int]int{}
	for i, r := range toneChars {
		if r == 0x25cc && !circle {
			glyphs = append(glyphs, sq) // keeps the glyph numbers
			continue
		}
		glyphs = append(glyphs, sq)
		m[int(r)] = i + 1
	}
	f, err := Parse(fonttest.Custom(glyphs, fonttest.CmapSub{Plat: 3, Enc: 10, Data: fonttest.Raw.Cmap12(m)}))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// The tone marks U+302E and U+302F move in front of the syllable they
// follow and join its cluster; after anything else they get a dotted circle
// (when the face has one) behind them. Expected glyphs are "glyph@character
// index" as hb-shape gave them for a face with these glyphs.
func TestHangulToneMarks(t *testing.T) {
	cases := []struct{ text, with, without string }{
		{"\uac00\u302e", "3@0 5@0", "3@0 5@0"},
		{"\uac00\u302f", "4@0 5@0", "4@0 5@0"},
		{"\u1112\u1161\u11ab\u302e", "3@0 7@0", "3@0 7@0"},
		{"\u1112\u1161\u302f", "4@0 9@0 10@0", "4@0 9@0 10@0"},
		{"\u302e", "3@0 13@0", "3@0"},
		{"\u302e\uac00", "3@0 13@0 5@1", "3@0 5@1"},
		{"\uac00\u302e\u302f", "3@0 5@0 4@0 13@0", "3@0 5@0 4@0"},
		{"\u1112\u302e\u1161", "9@0 3@0 13@0 10@2", "9@0 3@0 10@2"},
		{"\uac00\u11a8\u302e", "3@0 6@0", "3@0 6@0"},
		{"\u1112\u1161\u11ab\u302e\u302f", "3@0 7@0 4@0 13@0", "3@0 7@0 4@0"},
		{"\u3131\u302e", "14@0 3@0 13@0", "14@0 3@0"},
		{"\uac00\uac01\u302e", "5@0 3@1 6@1", "5@0 3@1 6@1"},
		{"\u302e\u302f", "3@0 13@0 4@0 13@0", "3@0 4@0"},
		{"\uac00\u302e\uac01", "3@0 5@0 6@2", "3@0 5@0 6@2"},
		{"\uac00\u200c\u302e", "5@0 1@1 3@1 13@1", "5@0 1@1 3@1"},
		{"\u1112\u1161\u11ab\u1112\u1161\u302e", "7@0 3@3 9@3 10@3", "7@0 3@3 9@3 10@3"},
		{"\u1100\u302e", "8@0 3@0 13@0", "8@0 3@0"},
		{"\u1112\u1161\u11ab\u302e\u11a8", "3@0 7@0 12@4", "3@0 7@0 12@4"},
		{"\u302e\u1112\u1161", "3@0 13@0 9@1 10@1", "3@0 9@1 10@1"},
		{" \u302e", "1@0 3@0 13@0", "1@0 3@0"},
	}
	for _, circle := range []bool{true, false} {
		face := toneFont(t, circle)
		for _, c := range cases {
			want := c.with
			if !circle {
				want = c.without
			}
			r, err := Shape(c.text, face, WithScript("Hang"))
			if err != nil {
				t.Fatal(err)
			}
			// Clusters are byte offsets; HarfBuzz's are character indices.
			idx := map[int]int{}
			for i := range []rune(c.text) {
				idx[len(string([]rune(c.text)[:i]))] = i
			}
			got := ""
			for i, g := range r.Glyphs {
				if i > 0 {
					got += " "
				}
				got += fmt.Sprintf("%d@%d", g, idx[r.Clusters[i]])
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("circle=%v %U: %s, want %s", circle, []rune(c.text), got, want)
			}
		}
	}
}
