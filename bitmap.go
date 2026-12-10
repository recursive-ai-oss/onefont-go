package onefont

// BitmapFormat is the encoding of a colour glyph's image bytes.
type BitmapFormat uint8

// Bitmap encodings. The package never decodes them; the caller does.
const (
	BitmapPNG BitmapFormat = iota + 1
	BitmapJPEG
	BitmapTIFF
)

// String names the encoding.
func (b BitmapFormat) String() string {
	switch b {
	case BitmapPNG:
		return "png"
	case BitmapJPEG:
		return "jpeg"
	case BitmapTIFF:
		return "tiff"
	}
	return "unknown"
}

// BitmapStrike describes one set of bitmaps of a face, made for one size.
type BitmapStrike struct {
	PpemX, PpemY int // pixels per em the bitmaps were drawn for
	PPI          int // resolution in pixels per inch, 0 when the table does not say (CBLC)
	// FromSbix is true for a strike of an sbix table, false for CBDT/CBLC.
	FromSbix bool

	table int // sbix: offset of the strike; cblc: offset of its BitmapSize record
}

// Bitmap is a colour glyph's encoded image and where to put it.
type Bitmap struct {
	Format BitmapFormat
	// Data is the encoded image. It aliases the font's bytes.
	Data []byte
	// Strike is the index in [Face.BitmapStrikes] of the strike it came from.
	Strike       int
	PpemX, PpemY int
	// X and Y give the position of the image's bottom left corner relative to
	// the glyph's origin on the baseline, in the strike's pixels, y up.
	X, Y int
	// Width and Height are the image size in pixels: from the metrics of a
	// CBDT glyph, from the header of a PNG in sbix, and 0 when unknown.
	Width, Height int
	// Advance is the horizontal advance in pixels from the CBDT metrics, 0
	// for sbix (use hmtx).
	Advance int
}

const maxBitmapStrikes = 256

func (f *Face) strikes() []BitmapStrike {
	f.strikeOnce.Do(func() {
		if t := f.Table(TagSbix); len(t) >= 8 && u16(t, 0) == 1 {
			n := min(u32(t, 4), maxBitmapStrikes)
			for i := range n {
				if !have(t, 8+4*i, 4) {
					break
				}
				off := u32(t, 8+4*i)
				if !have(t, off, 4+4*(f.numGlyphs+1)) {
					continue
				}
				f.strikeList = append(f.strikeList, BitmapStrike{PpemX: u16(t, off), PpemY: u16(t, off), PPI: u16(t, off+2), FromSbix: true, table: off})
			}
		}
		if t := f.Table(TagCBLC); len(t) >= 8 && u16(t, 0) >= 2 && f.HasTable(TagCBDT) {
			n := min(u32(t, 4), maxBitmapStrikes)
			for i := range n {
				r := 8 + 48*i
				if !have(t, r, 48) {
					break
				}
				f.strikeList = append(f.strikeList, BitmapStrike{PpemX: u8(t, r+44), PpemY: u8(t, r+45), table: r})
			}
		}
	})
	return f.strikeList
}

// BitmapStrikes lists the bitmap strikes of the face, the sbix ones first,
// then CBDT/CBLC, each in table order. The slice is shared; do not modify it.
func (f *Face) BitmapStrikes() []BitmapStrike { return f.strikes() }

// BitmapAt returns the bitmap of g in strike i, following sbix "dupe"
// glyphs. ok is false when the strike has no bitmap for g or it is in a
// format the package does not report (sbix "mask" and unknown types, CBDT
// formats other than the PNG ones, 17, 18 and 19).
func (f *Face) BitmapAt(g GlyphID, i int) (Bitmap, bool) {
	s := f.strikes()
	if i < 0 || i >= len(s) || int(g) >= f.numGlyphs {
		return Bitmap{}, false
	}
	var b Bitmap
	var ok bool
	if s[i].FromSbix {
		b, ok = f.sbixBitmap(g, s[i])
	} else {
		b, ok = f.cbdtBitmap(g, s[i])
	}
	b.Strike, b.PpemX, b.PpemY = i, s[i].PpemX, s[i].PpemY
	return b, ok
}

// BestBitmap returns the bitmap of g to draw at ppem pixels per em: from the
// smallest strike that has a bitmap for g and is at least ppem, or, when
// every such strike is smaller, from the largest.
func (f *Face) BestBitmap(g GlyphID, ppem int) (Bitmap, bool) {
	s := f.strikes()
	best := -1
	for i := range s {
		if _, ok := f.BitmapAt(g, i); !ok {
			continue
		}
		if best < 0 {
			best = i
			continue
		}
		cur, c := s[best].PpemY, s[i].PpemY
		if cur >= ppem && c >= ppem && c < cur || cur < ppem && c > cur {
			best = i
		}
	}
	if best < 0 {
		return Bitmap{}, false
	}
	return f.BitmapAt(g, best)
}

func (f *Face) sbixBitmap(g GlyphID, s BitmapStrike) (Bitmap, bool) {
	t := f.Table(TagSbix)
	for range 2 { // a dupe points at a glyph that is not itself a dupe
		o0, o1 := u32(t, s.table+4+4*int(g)), u32(t, s.table+8+4*int(g))
		if o1 <= o0+8 || !have(t, s.table+o0, o1-o0) {
			return Bitmap{}, false
		}
		rec := t[s.table+o0 : s.table+o1]
		kind := Tag(u32(rec, 4))
		data := rec[8:]
		b := Bitmap{X: i16(rec, 0), Y: i16(rec, 2), Data: data}
		switch kind {
		case MakeTag("png "):
			b.Format = BitmapPNG
			if len(data) >= 24 && string(data[1:4]) == "PNG" {
				b.Width, b.Height = u32(data, 16), u32(data, 20)
				if b.Width > 1<<16 || b.Height > 1<<16 {
					b.Width, b.Height = 0, 0
				}
			}
		case MakeTag("jpg "):
			b.Format = BitmapJPEG
		case MakeTag("tiff"):
			b.Format = BitmapTIFF
		case MakeTag("dupe"):
			if len(data) < 2 || int(u16(data, 0)) >= f.numGlyphs {
				return Bitmap{}, false
			}
			g = GlyphID(u16(data, 0))
			continue
		default:
			return Bitmap{}, false
		}
		return b, true
	}
	return Bitmap{}, false
}

// cbdtBitmap finds g in the index subtables of a CBLC strike and reads the
// image from CBDT.
func (f *Face) cbdtBitmap(g GlyphID, s BitmapStrike) (Bitmap, bool) {
	lc, dt := f.Table(TagCBLC), f.Table(TagCBDT)
	r := s.table
	arr, n := u32(lc, r), u32(lc, r+8)
	if n > 1<<16 || !have(lc, arr, 8*n) {
		return Bitmap{}, false
	}
	if int(g) < u16(lc, r+40) || int(g) > u16(lc, r+42) {
		return Bitmap{}, false
	}
	// Index subtable arrays are sorted by first glyph.
	i, found := 0, false
	lo, hi := 0, n
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		first, last := u16(lc, arr+8*m), u16(lc, arr+8*m+2)
		switch {
		case int(g) < first:
			hi = m
		case int(g) > last:
			lo = m + 1
		default:
			i, found = m, true
			lo = hi
		}
	}
	if !found {
		return Bitmap{}, false
	}
	first, last := u16(lc, arr+8*i), u16(lc, arr+8*i+2)
	sub := arr + u32(lc, arr+8*i+4)
	if !have(lc, sub, 8) {
		return Bitmap{}, false
	}
	idxFmt, imgFmt, base := u16(lc, sub), u16(lc, sub+2), u32(lc, sub+4)
	k := int(g) - first
	var start, end int
	var big bigMetrics
	haveBig := false
	switch idxFmt {
	case 1, 3:
		sz := 4
		if idxFmt == 3 {
			sz = 2
		}
		if !have(lc, sub+8, sz*(last-first+2)) {
			return Bitmap{}, false
		}
		rd := func(j int) int {
			if sz == 4 {
				return u32(lc, sub+8+4*j)
			}
			return u16(lc, sub+8+2*j)
		}
		start, end = rd(k), rd(k+1)
	case 2:
		if !have(lc, sub, 20) {
			return Bitmap{}, false
		}
		size := u32(lc, sub+8)
		start, end = k*size, (k+1)*size
		big, haveBig = readBigMetrics(lc, sub+12), true
	case 4:
		cnt := u32(lc, sub+8)
		if cnt > 1<<16 || !have(lc, sub+12, 4*(cnt+1)) {
			return Bitmap{}, false
		}
		lo, hi := 0, cnt
		pos := -1
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			v := u16(lc, sub+12+4*m)
			switch {
			case v < int(g):
				lo = m + 1
			case v > int(g):
				hi = m
			default:
				pos = m
				lo = hi
			}
		}
		if pos < 0 {
			return Bitmap{}, false
		}
		start, end = u16(lc, sub+12+4*pos+2), u16(lc, sub+12+4*(pos+1)+2)
	case 5:
		if !have(lc, sub, 24) {
			return Bitmap{}, false
		}
		size := u32(lc, sub+8)
		big, haveBig = readBigMetrics(lc, sub+12), true
		cnt := u32(lc, sub+20)
		if cnt > 1<<16 || !have(lc, sub+24, 2*cnt) {
			return Bitmap{}, false
		}
		pos := -1
		lo, hi := 0, cnt
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			v := u16(lc, sub+24+2*m)
			switch {
			case v < int(g):
				lo = m + 1
			case v > int(g):
				hi = m
			default:
				pos = m
				lo = hi
			}
		}
		if pos < 0 {
			return Bitmap{}, false
		}
		start, end = pos*size, (pos+1)*size
	default:
		return Bitmap{}, false
	}
	if end <= start || !have(dt, base+start, end-start) {
		return Bitmap{}, false
	}
	img := dt[base+start : base+end]
	var m bigMetrics
	var hdr int
	switch imgFmt {
	case 17:
		if len(img) < 9 {
			return Bitmap{}, false
		}
		m = bigMetrics{height: u8(img, 0), width: u8(img, 1), bearingX: int(int8(img[2])), bearingY: int(int8(img[3])), advance: u8(img, 4)}
		hdr = 5
	case 18:
		if len(img) < 12 {
			return Bitmap{}, false
		}
		m = readBigMetrics(img, 0)
		hdr = 8
	case 19:
		if !haveBig {
			return Bitmap{}, false
		}
		m = big
	default:
		return Bitmap{}, false
	}
	if !have(img, hdr, 4) {
		return Bitmap{}, false
	}
	n2 := u32(img, hdr)
	if !have(img, hdr+4, n2) {
		return Bitmap{}, false
	}
	return Bitmap{
		Format: BitmapPNG, Data: img[hdr+4 : hdr+4+n2],
		X: m.bearingX, Y: m.bearingY - m.height, Width: m.width, Height: m.height, Advance: m.advance,
	}, true
}

type bigMetrics struct{ height, width, bearingX, bearingY, advance int }

func readBigMetrics(b []byte, off int) bigMetrics {
	return bigMetrics{u8(b, off), u8(b, off+1), int(int8(u8(b, off+2))), int(int8(u8(b, off+3))), u8(b, off+4)}
}

// SVG glyph documents.

// SVGDocument is an SVG document that draws a range of glyphs.
type SVGDocument struct {
	// Data is the document as stored: UTF-8 SVG text, or gzip data when
	// Compressed. It aliases the font's bytes.
	Data []byte
	// Compressed is true when Data starts with the gzip magic number.
	Compressed bool
	// First and Last are the glyph IDs the document covers. In the document
	// an element with id "glyphN" draws glyph N.
	First, Last GlyphID
}

// SVGDocument returns the document of the face's SVG table that covers g.
func (f *Face) SVGDocument(g GlyphID) (SVGDocument, bool) {
	t := f.Table(TagSVG)
	if len(t) < 10 {
		return SVGDocument{}, false
	}
	list := u32(t, 2)
	n := u16(t, list)
	if !have(t, list, 2+12*n) {
		return SVGDocument{}, false
	}
	lo, hi := 0, n
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		r := list + 2 + 12*m
		switch {
		case int(g) < u16(t, r):
			hi = m
		case int(g) > u16(t, r+2):
			lo = m + 1
		default:
			off, ln := list+u32(t, r+4), u32(t, r+8)
			if !have(t, off, ln) {
				return SVGDocument{}, false
			}
			d := t[off : off+ln : off+ln]
			return SVGDocument{Data: d, Compressed: len(d) >= 2 && d[0] == 0x1f && d[1] == 0x8b, First: GlyphID(u16(t, r)), Last: GlyphID(u16(t, r+2))}, true
		}
	}
	return SVGDocument{}, false
}

// ColorFormats reports which colour representations the face has for g.
func (f *Face) ColorFormats(g GlyphID) ColorFormats {
	var r ColorFormats
	if c := f.Colors(); c != nil {
		if c.HasLayers(g) {
			r |= ColorLayers
		}
		if c.HasPaint(g) {
			r |= ColorPaint
		}
	}
	for i := range f.strikes() {
		if _, ok := f.BitmapAt(g, i); ok {
			r |= ColorBitmap
			break
		}
	}
	if _, ok := f.SVGDocument(g); ok {
		r |= ColorSVG
	}
	return r
}

// HasColorGlyphs reports whether the face has any colour glyph table that
// holds data: COLR, a bitmap strike, or SVG.
func (f *Face) HasColorGlyphs() bool {
	return f.colrOf() != nil || len(f.strikes()) > 0 || len(f.Table(TagSVG)) >= 10
}
