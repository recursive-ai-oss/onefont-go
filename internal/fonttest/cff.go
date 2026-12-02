package fonttest

// Type 2 charstring byte builders.
func num(n int) []byte {
	switch {
	case n >= -107 && n <= 107:
		return []byte{byte(n + 139)}
	case n >= 108 && n <= 1131:
		n -= 108
		return []byte{byte(n>>8) + 247, byte(n)}
	case n <= -108 && n >= -1131:
		n = -n - 108
		return []byte{byte(n>>8) + 251, byte(n)}
	}
	return cat([]byte{28}, u16(n))
}

// CharString joins numbers and operator bytes: ints are encoded as operands,
// byte slices are copied as they are.
func CharString(parts ...any) []byte {
	var b []byte
	for _, p := range parts {
		switch v := p.(type) {
		case int:
			b = append(b, num(v)...)
		case []byte:
			b = append(b, v...)
		}
	}
	return b
}

// Type 2 operator bytes used by the fixtures.
var (
	OpHstem     = []byte{1}
	OpHintmask  = []byte{19}
	OpRmoveto   = []byte{21}
	OpHlineto   = []byte{6}
	OpRrcurve   = []byte{8}
	OpCallsubr  = []byte{10}
	OpReturn    = []byte{11}
	OpEndchar   = []byte{14}
	OpCallgsubr = []byte{29}
	OpVstem     = []byte{3}
)

func index(items [][]byte) []byte {
	if len(items) == 0 {
		return u16(0)
	}
	b := cat(u16(len(items)), []byte{2}, u16(1))
	end := 1
	for _, it := range items {
		end += len(it)
		b = cat(b, u16(end))
	}
	for _, it := range items {
		b = cat(b, it)
	}
	return b
}

func dictInt(v int) []byte { return cat([]byte{29}, u32(v)) }

// CFFGlyphs describes the glyphs of the fixture CFF font. Glyph 0 is empty.
//
//	1: width argument, stems, a hint mask, square 500 by 700 from (100,0)
//	2: one curve, then a line closed through a local subroutine
//	3: a global subroutine that draws two lines
const NumCFFGlyphs = 4

func cffCharStrings(localBias int) [][]byte {
	// Subroutine numbers are written minus the bias.
	local := -localBias
	return [][]byte{
		CharString(OpEndchar),
		CharString(600, 0, 50, OpHstem, 100, 50, OpVstem, OpHintmask, []byte{0xC0},
			100, 0, OpRmoveto, 500, 700, -500, OpHlineto, OpEndchar),
		CharString(0, 0, OpRmoveto, 100, 200, 100, 0, 100, -200, OpRrcurve, local, OpCallsubr, OpEndchar),
		CharString(-107, OpCallgsubr, OpEndchar),
	}
}

// CFF returns a small OpenType font with CFF outlines (units per em 1000).
// Characters U+0041 to U+0043 map to glyphs 1 to 3.
func CFF() []byte { return cffFont(false, nil, nil, nil) }

// CFFCID returns the same glyphs in a CID-keyed CFF font with two Font DICTs
// selected by an FDSelect format 3 table: glyph 2 uses the second.
func CFFCID() []byte { return cffFont(true, nil, nil, nil) }

// CustomCFF returns a name-keyed CFF font with the given charstrings (glyph 0
// first), global subroutines and local subroutines, for tests that need
// arbitrary charstring bytes.
func CustomCFF(charstrings, gsubrs, lsubrs [][]byte) []byte {
	return cffFont(false, charstrings, gsubrs, lsubrs)
}

func cffFont(cid bool, custom, customG, customL [][]byte) []byte {
	// Local subroutine: draw a horizontal line back to x = 0, then return.
	localSub := CharString(-300, OpHlineto, OpReturn)
	localSub2 := CharString(-300, OpHlineto, OpReturn) // second Font DICT's copy
	// Global subroutine: move, then a horizontal and a vertical line.
	gsub := CharString(10, 20, OpRmoveto, 50, 60, OpHlineto, OpReturn)

	cs := cffCharStrings(107)
	numGlyphs := NumCFFGlyphs
	if custom != nil {
		cs, numGlyphs = custom, len(custom)
		gsub, localSub = nil, nil
	}
	charstrings := index(cs)

	header := []byte{1, 0, 4, 1}
	nameIx := index([][]byte{[]byte("Test")})
	stringIx := index(nil)
	gsubs, lsubs := [][]byte{gsub}, [][]byte{localSub}
	if custom != nil {
		gsubs, lsubs = customG, customL
	}
	gsubIx := index(gsubs)
	privOf := func() []byte { return cat(dictInt(6), []byte{19}) } // Subrs follow the DICT

	// Offsets are known once the sizes are: the Top DICT uses fixed 5-byte ints.
	build := func(topLen int) ([]byte, []byte) {
		pos := len(header) + len(nameIx) + (2 + 1 + 2*2 + topLen) + len(stringIx) + len(gsubIx)
		if !cid {
			csOff := pos
			privOff := csOff + len(charstrings)
			t := cat(dictInt(csOff), []byte{17}, dictInt(len(privOf())), dictInt(privOff), []byte{18})
			r := cat(charstrings, privOf(), index(lsubs))
			return t, r
		}
		csOff := pos
		priv0 := csOff + len(charstrings)
		sub0 := index([][]byte{localSub})
		priv1 := priv0 + len(privOf()) + len(sub0)
		sub1 := index([][]byte{localSub2})
		fdArrOff := priv1 + len(privOf()) + len(sub1)
		fd := func(privOff int) []byte {
			return cat(dictInt(len(privOf())), dictInt(privOff), []byte{18})
		}
		fdArr := index([][]byte{fd(priv0), fd(priv1)})
		fdSel := cat([]byte{3}, u16(2), u16(0), []byte{0}, u16(2), []byte{1}, u16(numGlyphs))
		fdSelOff := fdArrOff + len(fdArr)
		t := cat(dictInt(391), dictInt(392), dictInt(0), []byte{12, 30}, // ROS: registry, ordering, supplement SIDs
			dictInt(csOff), []byte{17}, dictInt(fdArrOff), []byte{12, 36}, dictInt(fdSelOff), []byte{12, 37})
		r := cat(charstrings, privOf(), sub0, privOf(), sub1, fdArr, fdSel)
		return t, r
	}
	top, _ := build(0)
	top, rest := build(len(top)) // the Top DICT's own size shifts what follows
	topIx := index([][]byte{top})
	cff := cat(header, nameIx, topIx, stringIx, gsubIx, rest)

	chars := map[int]int{0x41: 1, 0x42: 2, 0x43: 3}
	cmap := cmapTable(CmapSub{3, 1, cmap4(chars)})
	return Assemble(0x4F54544F, []Table{
		{"head", head(1000, 0)}, {"hhea", hhea(2)}, {"maxp", cat(u32(0x00005000), u16(numGlyphs))},
		{"hmtx", cat(u16(500), u16(0), u16(600), u16(10), u16(20), u16(30))},
		{"cmap", cmap}, {"CFF ", cff},
		{"name", nameTable([]NameRec{{PlatformWindows, 1, 0x409, 1, UTF16("Test CFF")}})},
		{"OS/2", os2(1)}, {"post", post(-100, 50)},
	})
}
