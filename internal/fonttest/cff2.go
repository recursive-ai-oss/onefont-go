package fonttest

// index2 builds a CFF2 INDEX: a 4-byte count, then offsets as in CFF.
func index2(items [][]byte) []byte {
	if len(items) == 0 {
		return u32(0)
	}
	b := cat(u32(len(items)), []byte{2}, u16(1))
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

// Extra Type 2 operators of CFF2.
var (
	OpVsindex = []byte{15}
	OpBlend   = []byte{16}
	OpVlineto = []byte{7}
)

// CFF2Store is the variation store the CFF2 fixtures carry: set 0 blends over
// region 0 (wght +1) and set 1 over region 1 (wght -1).
func CFF2Store() []byte {
	return VarStore(1, wghtRegion(),
		VarSet{Regions: []int{0}, Rows: [][]int{{0}}},
		VarSet{Regions: []int{1}, Rows: [][]int{{0}}})
}

// CFF2Glyphs is the charstring set of CFF2: glyph 0 is empty, glyph 1 blends a
// moveto and a line over region 0, glyph 2 selects set 1 with vsindex.
func CFF2Glyphs() [][]byte {
	cs := CharString
	return [][]byte{
		nil,
		cs(100, 200, 50, -100, 2, OpBlend, OpRmoveto, 300, 100, 1, OpBlend, OpHlineto, 400, OpVlineto),
		cs(1, OpVsindex, 100, 200, 50, -100, 2, OpBlend, OpRmoveto, 10, OpHlineto, 10, OpVlineto),
	}
}

// CFF2 returns a variable OpenType font with CFF2 outlines and a wght axis;
// see CFF2Glyphs for what the glyphs draw. Characters U+0041 and U+0042 map to
// glyphs 1 and 2.
func CFF2() []byte { return CustomCFF2(CFF2Glyphs(), nil, nil) }

// CustomCFF2 returns a CFF2 font whose charstrings, global subroutines and
// local subroutines are the given bytes, for tests that need arbitrary
// operators.
func CustomCFF2(charstrings, gsubrs, lsubrs [][]byte) []byte {
	store := CFF2Store()
	vstore := cat(u16(len(store)), store)
	const topLen = 3*5 + 1 + 2 + 1
	gsubIx := index2(gsubrs)
	vsOff := 5 + topLen + len(gsubIx)
	csOff := vsOff + len(vstore)
	csIx := index2(charstrings)
	fdOff := csOff + len(csIx)
	const privLen = 6
	fdIx := index2([][]byte{cat(dictInt(privLen), dictInt(0), []byte{18})})
	privOff := fdOff + len(fdIx)
	fdIx = index2([][]byte{cat(dictInt(privLen), dictInt(privOff), []byte{18})})
	priv := cat(dictInt(privLen), []byte{19}) // Subrs follow the Private DICT
	top := cat(dictInt(csOff), []byte{17}, dictInt(fdOff), []byte{12, 36}, dictInt(vsOff), []byte{24})
	cff2 := cat([]byte{2, 0, 5}, u16(len(top)), top, gsubIx, vstore, csIx, fdIx, priv, index2(lsubrs))

	n := len(charstrings)
	hmtx := cat(u16(500), u16(0))
	for range n - 1 {
		hmtx = cat(hmtx, u16(600), u16(10))
	}
	cmap := cmapTable(CmapSub{3, 1, cmap4(map[int]int{0x41: 1, 0x42: 2})})
	return Assemble(0x4F54544F, []Table{
		{"head", head(1000, 0)}, {"hhea", hhea(n)}, {"maxp", cat(u32(0x00005000), u16(n))},
		{"hmtx", hmtx}, {"cmap", cmap}, {"CFF2", cff2},
		{"fvar", Fvar(wghtAxis)}, {"OS/2", os2(2)}, {"post", post(-100, 50)},
	})
}
