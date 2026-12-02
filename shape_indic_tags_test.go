package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// indicTagFont builds a font with glyphs 1 for KA, 2 for the I vowel sign
// (the characters given), 3 for the dotted circle and 4 for a second
// consonant, and a GSUB whose scripts are the given tags, each with a locl
// lookup that turns glyph 1 into the glyph listed for the tag.
func indicTagFont(t testing.TB, ka, matra rune, scripts map[string]int) *Face {
	sq := fonttest.Raw.SimpleGlyph([]int{3}, []fonttest.GlyphPoint{{X: 0, Y: 0, On: true}, {X: 10, Y: 0, On: true}, {X: 10, Y: 10, On: true}, {X: 0, Y: 10, On: true}})
	glyphs := [][]byte{nil, sq, sq, sq, sq, sq}
	cmap := fonttest.Raw.Cmap12(map[int]int{int(ka): 1, int(matra): 2, 0x25CC: 3})

	// One lookup per script: single substitution 1 -> target.
	var tags []string
	for tag := range scripts {
		tags = append(tags, tag)
	}
	sortStrings(tags)
	n := len(tags)
	scriptList := be16(n)
	var scriptBodies []byte
	base := 2 + 6*n
	for i, tag := range tags {
		scriptList = join(scriptList, []byte(tag), be16(base+len(scriptBodies)))
		// Script with a default language system using feature i.
		scriptBodies = join(scriptBodies, be16(4, 0), be16(0, 0xFFFF, 1, i))
	}
	scriptList = join(scriptList, scriptBodies)
	featureList := be16(n)
	var feats []byte
	fbase := 2 + 6*n
	for i := range tags {
		featureList = join(featureList, []byte("locl"), be16(fbase+len(feats)))
		feats = join(feats, be16(0, 1, i))
	}
	featureList = join(featureList, feats)
	coverage := be16(1, 1, 1)
	var lookups []byte
	lookupList := be16(n)
	lbase := 2 + 2*n
	for _, tag := range tags {
		sub := join(be16(2, 8, 1, scripts[tag]), coverage) // format 2: glyph 1 becomes scripts[tag]
		lookup := join(be16(1, 0, 1, 8), sub)
		lookupList = join(lookupList, be16(lbase+len(lookups)))
		lookups = join(lookups, lookup)
	}
	lookupList = join(lookupList, lookups)
	hdr := 10
	gsub := join(be16(1, 0, hdr, hdr+len(scriptList), hdr+len(scriptList)+len(featureList)), scriptList, featureList, lookupList)
	data := fonttest.Custom(glyphs, fonttest.CmapSub{Plat: 3, Enc: 10, Data: cmap})
	f, err := Parse(withTables(t, data, fonttest.Table{Tag: "GSUB", Data: gsub}))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// A font that only has the older script tag ("deva") is shaped with the
// Indic shaper like one with the newer ("dev2"): its features are found,
// the vowel sign that is written before the consonant is moved there, and
// where a font has both tags the newer wins.
func TestIndicOldScriptTags(t *testing.T) {
	cases := []struct {
		script, oldTag, newTag string
		ka, matra              rune
		preBase                bool
	}{
		{"Deva", "deva", "dev2", 0x915, 0x93F, true},
		{"Beng", "beng", "bng2", 0x995, 0x9BF, true},
		{"Guru", "guru", "gur2", 0xA15, 0xA3F, true},
		{"Gujr", "gujr", "gjr2", 0xA95, 0xABF, true},
		{"Orya", "orya", "ory2", 0xB15, 0xB3F, false},
		{"Taml", "taml", "tml2", 0xB95, 0xBBF, false},
		{"Telu", "telu", "tel2", 0xC15, 0xC3F, false},
		{"Knda", "knda", "knd2", 0xC95, 0xCBF, false},
		{"Mlym", "mlym", "mlm2", 0xD15, 0xD3F, false},
	}
	for _, c := range cases {
		text := string([]rune{c.ka, c.matra})
		shape := func(f *Face) []GlyphID {
			r, err := Shape(text, f, WithScript(c.script))
			if err != nil {
				t.Fatal(err)
			}
			return r.Glyphs
		}
		// Only the old tag: its locl lookup runs (KA becomes glyph 4).
		got := shape(indicTagFont(t, c.ka, c.matra, map[string]int{c.oldTag: 4}))
		want := []GlyphID{4, 2}
		first := 0 // where the consonant ends up
		if c.preBase {
			want = []GlyphID{2, 4}
			first = 1
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s, %s only: %v, want %v", c.script, c.oldTag, got, want)
		}
		// Only the new tag: the same.
		if got := shape(indicTagFont(t, c.ka, c.matra, map[string]int{c.newTag: 4})); !reflect.DeepEqual(got, want) {
			t.Errorf("%s, %s only: %v, want %v", c.script, c.newTag, got, want)
		}
		// Both: the new tag's lookup (to glyph 5) wins.
		want[first] = 5
		if got := shape(indicTagFont(t, c.ka, c.matra, map[string]int{c.oldTag: 4, c.newTag: 5})); !reflect.DeepEqual(got, want) {
			t.Errorf("%s, both tags: %v, want %v", c.script, got, want)
		}
		// Neither: an unrelated script's table is not used.
		want[first] = 1
		if got := shape(indicTagFont(t, c.ka, c.matra, map[string]int{"arab": 4})); !reflect.DeepEqual(got, want) {
			t.Errorf("%s, arab only: %v, want %v", c.script, got, want)
		}
	}
}
