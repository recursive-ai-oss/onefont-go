package fonttest

import "encoding/binary"

// GlyphPoint is one TrueType outline point.
type GlyphPoint struct {
	X, Y int
	On   bool
}

// simpleGlyph encodes a simple glyph with the short-vector, same-value and
// repeat-flag compressions, so readers meet every flag form.
func simpleGlyph(ends []int, pts []GlyphPoint) []byte { return SimpleGlyph(ends, pts, nil) }

// SimpleGlyph is simpleGlyph with a hinting program in the glyph.
func SimpleGlyph(ends []int, pts []GlyphPoint, instr []byte) []byte {
	b := cat(u16(len(ends)), u16(0), u16(0), u16(1000), u16(1000))
	for _, e := range ends {
		b = cat(b, u16(e))
	}
	b = cat(b, u16(len(instr)), instr)
	var flags, xs, ys []byte
	px, py := 0, 0
	var prev byte
	run := 0
	flush := func() {
		switch {
		case run == 0:
		case run == 1:
			flags = append(flags, prev)
		default:
			flags = append(flags, prev|8, byte(run-1))
		}
		run = 0
	}
	for _, p := range pts {
		var f byte
		if p.On {
			f |= 1
		}
		enc := func(d int, short, same byte, out *[]byte) {
			switch {
			case d == 0:
				f |= same
			case d > -256 && d < 256:
				f |= short
				if d > 0 {
					f |= same
					*out = append(*out, byte(d))
				} else {
					*out = append(*out, byte(-d))
				}
			default:
				*out = binary.BigEndian.AppendUint16(*out, uint16(int16(d)))
			}
		}
		enc(p.X-px, 2, 0x10, &xs)
		enc(p.Y-py, 4, 0x20, &ys)
		px, py = p.X, p.Y
		if run > 0 && f == prev && run < 255 {
			run++
		} else {
			flush()
			prev, run = f, 1
		}
	}
	flush()
	return cat(b, flags, xs, ys)
}

// component is one composite glyph component with word arguments.
type component struct {
	glyph      int
	flags      int
	a1, a2     int
	transform  []byte
	pointMatch bool
}

func compositeGlyph(comps ...component) []byte {
	b := cat(u16(0xFFFF), u16(0), u16(0), u16(1000), u16(1000))
	for i, c := range comps {
		fl := c.flags | 1 // words
		if !c.pointMatch {
			fl |= 2
		}
		if i < len(comps)-1 {
			fl |= 0x20
		}
		b = cat(b, u16(fl), u16(c.glyph), u16(c.a1), u16(c.a2), c.transform)
	}
	return b
}

// Glyph numbers and code points of the font TrueType returns.
const (
	GlyphNotdef       = 0 // empty
	GlyphSquare       = 1 // U+0041: 500 by 700 square, all points on the curve
	GlyphCurve        = 2 // U+0042: one on-curve chord closed by a quadratic arc
	GlyphAllOff       = 3 // U+0043: four off-curve points, all midpoints implied
	GlyphComposite    = 4 // U+0044: square shifted by (100,200) and curve at half scale
	GlyphMatched      = 5 // U+0045: two squares joined by point matching
	GlyphSelfRef      = 6 // U+0046: composite that contains itself
	NumTrueTypeGlyphs = 7
)

// TrueType returns a small TrueType font (units per em 1000) with seven
// glyphs, the cmap formats 4 and 12, name, OS/2 version 2, post and a kern
// table. Characters U+0041 to U+0046 map to glyphs 1 to 6.
func TrueType() []byte {
	glyphs := [][]byte{
		nil,
		simpleGlyph([]int{3}, []GlyphPoint{{0, 0, true}, {500, 0, true}, {500, 700, true}, {0, 700, true}}),
		simpleGlyph([]int{2}, []GlyphPoint{{0, 0, true}, {250, 500, false}, {500, 0, true}}),
		simpleGlyph([]int{3}, []GlyphPoint{{0, 0, false}, {100, 0, false}, {100, 100, false}, {0, 100, false}}),
		compositeGlyph(
			component{glyph: 1, a1: 100, a2: 200},
			component{glyph: 2, a1: 0, a2: 0, flags: 0x8, transform: u16(0x2000)}),
		compositeGlyph(
			component{glyph: 1, a1: 0, a2: 0},
			component{glyph: 1, a1: 2, a2: 0, pointMatch: true}),
		compositeGlyph(component{glyph: 6, a1: 0, a2: 0}),
	}
	chars := map[int]int{0x41: 1, 0x42: 2, 0x43: 3, 0x44: 4, 0x45: 5, 0x46: 6}
	font := truetype(glyphs, cmap4(chars), cmap12(map[int]int{0x41: 1, 0x42: 2, 0x1F600: 3}))
	return font
}

// Custom returns a TrueType font whose glyphs are the given raw glyf entries
// (glyph 0 first; nil is an empty glyph) and whose cmap holds the given
// encoding records. Tests and fuzz targets use it to put arbitrary bytes
// where a reader will meet them.
func Custom(glyphs [][]byte, subs ...CmapSub) []byte { return truetypeWith(glyphs, subs) }

func truetype(glyphs [][]byte, sub4, sub12 []byte) []byte {
	subs := []CmapSub{{3, 1, sub4}}
	if sub12 != nil {
		subs = append(subs, CmapSub{3, 10, sub12})
	}
	return truetypeWith(glyphs, subs)
}

func truetypeWith(glyphs [][]byte, subs []CmapSub) []byte {
	var glyf, loca []byte
	for _, g := range glyphs {
		loca = cat(loca, u32(len(glyf)))
		glyf = cat(glyf, g)
		for len(glyf)%4 != 0 {
			glyf = append(glyf, 0)
		}
	}
	loca = cat(loca, u32(len(glyf)))

	// Advances for glyphs 0 to 4; later glyphs reuse the last one.
	hmtx := cat(u16(500), u16(0), u16(600), u16(10), u16(610), u16(20), u16(620), u16(30), u16(630), u16(40), u16(50), u16(60))
	cmap := cmapTable(subs...)
	name := nameTable(BaseNames())
	return Assemble(0x00010000, []Table{
		{"head", head(1000, 1)}, {"hhea", hhea(5)}, {"maxp", maxp(len(glyphs))},
		{"hmtx", hmtx}, {"cmap", cmap}, {"glyf", glyf}, {"loca", loca},
		{"name", name}, {"OS/2", os2(2)}, {"post", post(0xFFFF&-100, 50)},
		{"kern", kern0([][3]int{{1, 2, 0xFFFF & -30}, {2, 3, 15}})},
	})
}

// Platform IDs for name records.
const (
	PlatformMac     = 1
	PlatformWindows = 3
)

// Raw exposes the table builders for tests that damage one table.
var Raw = struct {
	Head        func(upem, locaFormat int) []byte
	Hhea        func(numHMetrics int) []byte
	Maxp        func(numGlyphs int) []byte
	Name        func([]NameRec) []byte
	Cmap4       func(map[int]int) []byte
	Cmap12      func(map[int]int) []byte
	SimpleGlyph func(ends []int, pts []GlyphPoint) []byte
}{head, hhea, maxp, nameTable, cmap4, cmap12, simpleGlyph}

// BaseNames returns the name records of TrueType().
func BaseNames() []NameRec {
	return []NameRec{
		{PlatformMac, 0, 0, 1, []byte("Mac Family")},
		{PlatformWindows, 1, 0x409, 1, UTF16("Test Family")},
		{PlatformWindows, 1, 0x409, 2, UTF16("Regular")},
		{PlatformWindows, 1, 0x409, 4, UTF16("Test Family Regular")},
		{PlatformWindows, 1, 0x409, 6, UTF16("TestFamily-Regular")},
		{PlatformWindows, 1, 0x409, 16, UTF16("Test Typographic")},
		{PlatformMac, 0, 0, 4, []byte("Caf\x8e")},
	}
}

// Cover returns a TrueType font whose cmap maps each character of chars (in
// the Basic Multilingual Plane) to its own square glyph, numbered from 1 in
// the order given. Every glyph is 500 units wide. Tests and examples use it
// to make fonts that cover chosen scripts for fallback.
func Cover(chars string) []byte {
	glyphs := [][]byte{nil}
	m := map[int]int{}
	for _, r := range chars {
		if _, dup := m[int(r)]; dup {
			continue
		}
		glyphs = append(glyphs, simpleGlyph([]int{3}, []GlyphPoint{{0, 0, true}, {400, 0, true}, {400, 700, true}, {0, 700, true}}))
		m[int(r)] = len(glyphs) - 1
	}
	return truetypeWith(glyphs, []CmapSub{{3, 1, cmap4(m)}})
}
