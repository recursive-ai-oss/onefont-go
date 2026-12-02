package onefont

import (
	"errors"
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

func mustParse(t testing.TB, data []byte, opts ...Option) *Face {
	t.Helper()
	f, err := Parse(data, opts...)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return f
}

// shape renders a path as compact text: M x y, L x y, Q cx cy x y, C ..., Z.
func shape(p Path) []PathSegment { return p.Segments }

func seg(kind PathSegmentKind, pts ...float32) PathSegment {
	var s PathSegment
	s.Kind = kind
	for i := 0; i+1 < len(pts); i += 2 {
		s.Pts[i/2] = Point{pts[i], pts[i+1]}
	}
	return s
}

func TestTrueTypeFont(t *testing.T) {
	f := mustParse(t, fonttest.TrueType())
	if f.UnitsPerEm() != 1000 || f.NumGlyphs() != 7 || f.OutlineFormat() != OutlineTrueType {
		t.Fatalf("basics: %d %d %v", f.UnitsPerEm(), f.NumGlyphs(), f.OutlineFormat())
	}
	m := f.Metrics()
	want := Metrics{UnitsPerEm: 1000, NumGlyphs: 7, Ascender: 800, Descender: -200, LineGap: 90,
		Weight: 700, Width: 5, TypoAscent: 750, TypoDescent: -250, TypoLineGap: 100, WinAscent: 900, WinDescent: 200,
		XHeight: 520, CapHeight: 710, StrikeoutPosition: 300, StrikeoutSize: 50,
		SubscriptYOffset: 75, SuperscriptYOffset: -350, UnderlinePosition: -100, UnderlineThickness: 50}
	m.UseTypoMetrics, m.IsItalic, m.IsBold = false, false, false
	if m != want {
		t.Errorf("metrics\n got %+v\nwant %+v", m, want)
	}
	// Glyphs 0 to 4 have their own advance; 5 and 6 reuse the last, with bearings from the trailing array.
	for g, w := range [][2]int32{{500, 0}, {600, 10}, {610, 20}, {620, 30}, {630, 40}, {630, 50}, {630, 60}, {630, 0}} {
		if a, l := f.HMetrics(GlyphID(g)); a != w[0] || l != w[1] {
			t.Errorf("HMetrics(%d) = %d, %d; want %v", g, a, l, w)
		}
	}
	// The (3,10) subtable is preferred over (3,1): it lacks U+0043.
	for r, w := range map[rune]GlyphID{0x41: 1, 0x42: 2, 0x43: 0, 0x1F600: 3, -1: 0, 0x110000: 0, 0x44: 0} {
		if g := f.GlyphIndex(r); g != w {
			t.Errorf("GlyphIndex(%U) = %d, want %d", r, g, w)
		}
	}
	if f.LegacyKern(1, 2) != -30 || f.LegacyKern(2, 3) != 15 || f.LegacyKern(3, 2) != 0 {
		t.Errorf("kern: %d %d %d", f.LegacyKern(1, 2), f.LegacyKern(2, 3), f.LegacyKern(3, 2))
	}
	if f.Family() != "Test Typographic" || f.Subfamily() != "Regular" || f.FullName() != "Test Family Regular" ||
		f.PostScriptName() != "TestFamily-Regular" || f.Name(NameFamily) != "Test Family" || f.Name(NameVersion) != "" {
		t.Errorf("names: %q %q %q %q", f.Family(), f.Subfamily(), f.FullName(), f.PostScriptName())
	}
	var mac string
	for r := range f.NameRecords() {
		if r.Platform == PlatformMacintosh && r.ID == NameFull {
			mac = r.Value
		}
	}
	if mac != "Café" {
		t.Errorf("Mac Roman name = %q", mac)
	}
	if !f.HasTable(TagKern) || f.HasTable(TagGSUB) || f.Table(TagGSUB) != nil || len(f.Table(TagGlyf)) == 0 {
		t.Error("table access")
	}
	tags := f.Tags()
	for i := 1; i < len(tags); i++ {
		if tags[i-1] >= tags[i] {
			t.Fatal("tags not ascending")
		}
	}
}

func TestMacRomanTable(t *testing.T) {
	if macRoman[0x8E-0x80] != 'é' || macRoman[0xDB-0x80] != '€' || macRoman[0xFF-0x80] != 'ˇ' {
		t.Error("Mac Roman table misplaced")
	}
}

func TestTrueTypeOutlines(t *testing.T) {
	f := mustParse(t, fonttest.TrueType())
	cases := map[GlyphID][]PathSegment{
		0: nil,
		1: {seg(PathMove, 0, 0), seg(PathLine, 500, 0), seg(PathLine, 500, 700), seg(PathLine, 0, 700), seg(PathClose)},
		2: {seg(PathMove, 0, 0), seg(PathQuad, 250, 500, 500, 0), seg(PathClose)},
		// Four off-curve points: each midpoint becomes an on-curve point; the
		// contour starts at the midpoint of the last and first.
		3: {seg(PathMove, 0, 50), seg(PathQuad, 0, 0, 50, 0), seg(PathQuad, 100, 0, 100, 50),
			seg(PathQuad, 100, 100, 50, 100), seg(PathQuad, 0, 100, 0, 50), seg(PathClose)},
		// A square moved by (100,200), then the curve glyph at half scale.
		4: {seg(PathMove, 100, 200), seg(PathLine, 600, 200), seg(PathLine, 600, 900), seg(PathLine, 100, 900), seg(PathClose),
			seg(PathMove, 0, 0), seg(PathQuad, 125, 250, 250, 0), seg(PathClose)},
		// Second square's point 0 is placed on the first square's point 2.
		5: {seg(PathMove, 0, 0), seg(PathLine, 500, 0), seg(PathLine, 500, 700), seg(PathLine, 0, 700), seg(PathClose),
			seg(PathMove, 500, 700), seg(PathLine, 1000, 700), seg(PathLine, 1000, 1400), seg(PathLine, 500, 1400), seg(PathClose)},
	}
	for g, want := range cases {
		p, err := f.GlyphPath(g)
		if err != nil {
			t.Fatalf("glyph %d: %v", g, err)
		}
		if !reflect.DeepEqual(shape(p), want) {
			t.Errorf("glyph %d\n got %v\nwant %v", g, p.Segments, want)
		}
	}
	if err := f.Outline(6, &Path{}); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("self-referencing composite: %v", err)
	}
	if err := f.Outline(7, &Path{}); !errors.Is(err, ErrGlyphID) {
		t.Errorf("glyph past the end: %v", err)
	}
	// Reusing the scratch gives the same answer as the first call.
	p1, _ := f.GlyphPath(4)
	p2, _ := f.GlyphPath(4)
	if !reflect.DeepEqual(p1, p2) {
		t.Error("second call differs")
	}
}

func TestCFFOutlines(t *testing.T) {
	for name, data := range map[string][]byte{"name-keyed": fonttest.CFF(), "cid-keyed": fonttest.CFFCID()} {
		f := mustParse(t, data)
		if f.OutlineFormat() != OutlineCFF {
			t.Fatalf("%s: format %v", name, f.OutlineFormat())
		}
		cases := map[GlyphID][]PathSegment{
			0: nil,
			1: {seg(PathMove, 100, 0), seg(PathLine, 600, 0), seg(PathLine, 600, 700), seg(PathLine, 100, 700), seg(PathClose)},
			2: {seg(PathMove, 0, 0), {Kind: PathCubic, Pts: [3]Point{{100, 200}, {200, 200}, {300, 0}}},
				seg(PathLine, 0, 0), seg(PathClose)},
			3: {seg(PathMove, 10, 20), seg(PathLine, 60, 20), seg(PathLine, 60, 80), seg(PathClose)},
		}
		for g, want := range cases {
			p, err := f.GlyphPath(g)
			if err != nil {
				t.Fatalf("%s glyph %d: %v", name, g, err)
			}
			if !reflect.DeepEqual(shape(p), want) {
				t.Errorf("%s glyph %d\n got %v\nwant %v", name, g, p.Segments, want)
			}
		}
	}
}

func TestCollectionAndErrors(t *testing.T) {
	ttc := fonttest.Collection(fonttest.TrueType(), fonttest.CFF())
	if n, err := NumFaces(ttc); n != 2 || err != nil {
		t.Fatalf("NumFaces = %d, %v", n, err)
	}
	if f := mustParse(t, ttc, WithFace(1)); f.OutlineFormat() != OutlineCFF {
		t.Error("face 1 should be the CFF font")
	}
	if f := mustParse(t, ttc); f.OutlineFormat() != OutlineTrueType {
		t.Error("face 0 should be the TrueType font")
	}
	single := fonttest.TrueType()
	cases := []struct {
		name string
		data []byte
		opt  []Option
		want error
	}{
		{"face past the collection", ttc, []Option{WithFace(2)}, ErrFaceIndex},
		{"negative face", ttc, []Option{WithFace(-1)}, ErrFaceIndex},
		{"face 1 of a single font", single, []Option{WithFace(1)}, ErrFaceIndex},
		{"empty", nil, nil, ErrInvalidFont},
		{"four bytes", single[:4], nil, ErrInvalidFont},
		{"truncated directory", single[:30], nil, ErrInvalidFont},
		{"table past the end", single[:len(single)-40], nil, ErrInvalidFont},
		{"woff", append([]byte("wOFF"), make([]byte, 60)...), nil, ErrUnsupportedFormat},
		{"unknown version", append([]byte("junk"), make([]byte, 60)...), nil, ErrInvalidFont},
	}
	for _, c := range cases {
		_, err := Parse(c.data, c.opt...)
		if !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
		var fe *FontError
		if err != nil && !errors.As(err, &fe) {
			t.Errorf("%s: error is not a *FontError", c.name)
		}
	}
}

// damage returns a copy of a font with one table's bytes replaced.
func damage(t *testing.T, font []byte, tag string, fn func(b []byte)) []byte {
	t.Helper()
	out := append([]byte(nil), font...)
	f := mustParse(t, font)
	b := f.Table(MakeTag(tag))
	if b == nil {
		t.Fatalf("no %s table", tag)
	}
	// The table's position in out is its offset from the start of font.
	for _, r := range f.dir {
		if r.tag == MakeTag(tag) {
			fn(out[r.off : r.off+r.len])
		}
	}
	return out
}

func TestHeaderValidation(t *testing.T) {
	font := fonttest.TrueType()
	for name, fn := range map[string]func([]byte){
		"unitsPerEm 0":     func(b []byte) { b[18], b[19] = 0, 0 },
		"unitsPerEm 65535": func(b []byte) { b[18], b[19] = 0xFF, 0xFF },
		"loca format 7":    func(b []byte) { b[51] = 7 },
	} {
		if _, err := Parse(damage(t, font, "head", fn)); !errors.Is(err, ErrInvalidFont) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Damaged glyph data fails per glyph, never at load.
	bad := damage(t, font, "loca", func(b []byte) { b[7], b[6], b[5], b[4] = 0xFF, 0xFF, 0xFF, 0xFF })
	f := mustParse(t, bad)
	if err := f.Outline(1, &Path{}); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("loca past glyf: %v", err)
	}
}

func be(parts ...[]int) []byte {
	// Each part is {width, value}.
	var b []byte
	for _, x := range parts {
		for i := x[0] - 1; i >= 0; i-- {
			b = append(b, byte(x[1]>>(8*i)))
		}
	}
	return b
}

func w16(v int) []int { return []int{2, v} }
func w32(v int) []int { return []int{4, v} }

func TestCmapFormats(t *testing.T) {
	// Formats 0, 6, 10 and 13 through the Custom builder, checked against the
	// lookups the specification defines.
	f0 := make([]byte, 262)
	f0[6+65] = 7
	type tc struct {
		data []byte
		want map[rune]GlyphID
	}
	subs := map[string]tc{
		"format 0": {f0, map[rune]GlyphID{65: 7, 66: 0, 300: 0}},
		"format 6": {be(w16(6), w16(16), w16(0), w16(0x30), w16(3), w16(5), w16(6), w16(7)),
			map[rune]GlyphID{0x2F: 0, 0x30: 5, 0x32: 7, 0x33: 0}},
		"format 10": {be(w16(10), w16(0), w32(24), w32(0), w32(0x10000), w32(2), w16(8), w16(9)),
			map[rune]GlyphID{0xFFFF: 0, 0x10000: 8, 0x10001: 9, 0x10002: 0}},
		"format 13": {be(w16(13), w16(0), w32(28), w32(0), w32(1), w32(0x41), w32(0x5A), w32(4)),
			map[rune]GlyphID{0x40: 0, 0x41: 4, 0x50: 4, 0x5A: 4, 0x5B: 0}},
	}
	for name, c := range subs {
		f := mustParse(t, fonttest.Custom([][]byte{nil, nil}, fonttest.CmapSub{Plat: 3, Enc: 1, Data: c.data}))
		for r, want := range c.want {
			if g := f.GlyphIndex(r); g != want {
				t.Errorf("%s: GlyphIndex(%#x) = %d, want %d", name, r, g, want)
			}
		}
	}
}
