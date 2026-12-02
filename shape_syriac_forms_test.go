package onefont

import (
	"fmt"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// The Syriac test face has glyph 1 for the space, glyphs 2 to 8 for the
// letters of syriacLetters and, for letter i and feature f of syriacForms,
// glyph 9+7*i+f. Its GSUB has one single substitution lookup for each feature
// the test asks for, turning every letter into its glyph for that feature.
var (
	syriacLetters = []rune{0x710, 0x712, 0x715, 0x720, 0x72a, 0x71c, 0x717}
	syriacForms   = []string{"isol", "init", "medi", "fina", "fin2", "fin3", "med2"}
)

func syriacFormFont(t testing.TB, have []string) *Face {
	sq := fonttest.Raw.SimpleGlyph([]int{3}, []fonttest.GlyphPoint{{X: 0, Y: 0, On: true}, {X: 10, Y: 0, On: true}, {X: 10, Y: 10, On: true}, {X: 0, Y: 10, On: true}})
	glyphs := [][]byte{nil}
	for range 1 + 7 + 7*7 {
		glyphs = append(glyphs, sq)
	}
	m := map[int]int{0x20: 1}
	for i, r := range syriacLetters {
		m[int(r)] = 2 + i
	}
	n := len(have)
	scriptList := join(be16(1), []byte("syrc"), be16(8), be16(4, 0), be16(0, 0xFFFF, n))
	featureList := be16(n)
	var feats, lookupBodies []byte
	lookupList := be16(n)
	for i, f := range have {
		scriptList = join(scriptList, be16(i))
		featureList = join(featureList, []byte(f), be16(2+6*n+len(feats)))
		feats = join(feats, be16(0, 1, i))
		fidx := 0
		for k, name := range syriacForms {
			if name == f {
				fidx = k
			}
		}
		subst := be16(2, 20, 7)
		for k := range syriacLetters {
			subst = join(subst, be16(9+7*k+fidx))
		}
		subst = join(subst, be16(1, 7, 2, 3, 4, 5, 6, 7, 8))
		lookupList = join(lookupList, be16(2+2*n+len(lookupBodies)))
		lookupBodies = join(lookupBodies, be16(1, 0, 1, 8), subst)
	}
	featureList = join(featureList, feats)
	lookupList = join(lookupList, lookupBodies)
	gsub := join(be16(1, 0, 10, 10+len(scriptList), 10+len(scriptList)+len(featureList)), scriptList, featureList, lookupList)
	data := withTables(t, fonttest.Custom(glyphs, fonttest.CmapSub{Plat: 3, Enc: 10, Data: fonttest.Raw.Cmap12(m)}),
		fonttest.Table{Tag: "GSUB", Data: gsub})
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// A font that lacks the med2 feature, or fin2 and fin3, gives the letters
// that call for them no form at all: they keep their plain glyph, rather than
// borrowing the medial or final form. Expected glyphs ("glyph@byte offset")
// are hb-shape's for the same font.
func TestSyriacMissingForms(t *testing.T) {
	basic := []string{"isol", "init", "medi", "fina"}
	cases := []struct {
		name string
		have []string
		rows [][2]string
	}{
		{"no med2", append(basic[:4:4], "fin2", "fin3"), [][2]string{
			{"\u0710", "9@0"},
			{"\u0712", "16@0"},
			{"\u0715", "23@0"},
			{"\u0710\u0710", "13@2 9@0"},
			{"\u0710\u0712", "16@2 9@0"},
			{"\u0710\u0715", "23@2 9@0"},
			{"\u0712\u0710", "12@2 17@0"},
			{"\u0712\u0712", "19@2 17@0"},
			{"\u0712\u0715", "26@2 17@0"},
			{"\u0715\u0710", "14@2 23@0"},
			{"\u0715\u0712", "16@2 23@0"},
			{"\u0715\u0715", "23@2 23@0"},
			{"\u0710\u0710\u0710", "13@4 9@2 9@0"},
			{"\u0710\u0710\u0712", "16@4 9@2 9@0"},
			{"\u0710\u0710\u0715", "23@4 9@2 9@0"},
			{"\u0710\u0712\u0710", "12@4 17@2 9@0"},
			{"\u0710\u0712\u0712", "19@4 17@2 9@0"},
			{"\u0710\u0712\u0715", "26@4 17@2 9@0"},
			{"\u0710\u0715\u0710", "14@4 23@2 9@0"},
			{"\u0710\u0715\u0712", "16@4 23@2 9@0"},
			{"\u0710\u0715\u0715", "23@4 23@2 9@0"},
			{"\u0712\u0710\u0710", "13@4 2@2 17@0"},
			{"\u0712\u0710\u0712", "16@4 2@2 17@0"},
			{"\u0712\u0710\u0715", "23@4 2@2 17@0"},
			{"\u0712\u0712\u0710", "12@4 18@2 17@0"},
			{"\u0712\u0715\u0710", "14@4 26@2 17@0"},
			{"\u0715\u0710\u0710", "13@4 9@2 23@0"},
			{"\u0715\u0710\u0712", "16@4 9@2 23@0"},
			{"\u0715\u0710\u0715", "23@4 9@2 23@0"},
			{"\u0715\u0712\u0710", "12@4 17@2 23@0"},
			{"\u0715\u0715\u0710", "14@4 23@2 23@0"},
		}},
		{"no fin2 and fin3", append(basic[:4:4], "med2"), [][2]string{
			{"\u0710", "9@0"},
			{"\u0712", "16@0"},
			{"\u0715", "23@0"},
			{"\u0710\u0710", "2@2 9@0"},
			{"\u0710\u0712", "16@2 9@0"},
			{"\u0710\u0715", "23@2 9@0"},
			{"\u0712\u0710", "12@2 17@0"},
			{"\u0712\u0712", "19@2 17@0"},
			{"\u0712\u0715", "26@2 17@0"},
			{"\u0715\u0710", "2@2 23@0"},
			{"\u0715\u0712", "16@2 23@0"},
			{"\u0715\u0715", "23@2 23@0"},
			{"\u0710\u0710\u0710", "2@4 9@2 9@0"},
			{"\u0710\u0710\u0712", "16@4 9@2 9@0"},
			{"\u0710\u0710\u0715", "23@4 9@2 9@0"},
			{"\u0710\u0712\u0710", "12@4 17@2 9@0"},
			{"\u0710\u0712\u0712", "19@4 17@2 9@0"},
			{"\u0710\u0712\u0715", "26@4 17@2 9@0"},
			{"\u0710\u0715\u0710", "2@4 23@2 9@0"},
			{"\u0710\u0715\u0712", "16@4 23@2 9@0"},
			{"\u0710\u0715\u0715", "23@4 23@2 9@0"},
			{"\u0712\u0710\u0710", "2@4 15@2 17@0"},
			{"\u0712\u0710\u0712", "16@4 15@2 17@0"},
			{"\u0712\u0710\u0715", "23@4 15@2 17@0"},
			{"\u0712\u0712\u0710", "12@4 18@2 17@0"},
			{"\u0712\u0715\u0710", "2@4 26@2 17@0"},
			{"\u0715\u0710\u0710", "2@4 9@2 23@0"},
			{"\u0715\u0710\u0712", "16@4 9@2 23@0"},
			{"\u0715\u0710\u0715", "23@4 9@2 23@0"},
			{"\u0715\u0712\u0710", "12@4 17@2 23@0"},
			{"\u0715\u0715\u0710", "2@4 23@2 23@0"},
		}},
	}
	for _, c := range cases {
		face := syriacFormFont(t, c.have)
		for _, row := range c.rows {
			r, err := Shape(row[0], face, WithScript("Syrc"))
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			for i, g := range r.Glyphs {
				if i > 0 {
					got += " "
				}
				got += fmt.Sprintf("%d@%d", g, r.Clusters[i])
			}
			if got != row[1] {
				t.Errorf("%s %+q: %s, want %s", c.name, row[0], got, row[1])
			}
		}
	}
}
