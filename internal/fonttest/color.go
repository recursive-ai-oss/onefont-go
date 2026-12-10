package fonttest

import "sort"

// Builders for colour glyph tables. They take field values as plain
// integers so a test can state exactly which bytes a reader will meet.

// Paint is one COLR version 1 paint under construction: its fixed fields and
// the sub-objects its offsets point to.
type Paint struct {
	body []byte
	subs []paintSub
}

type paintSub struct {
	pos, size int // where the offset field sits in body, and its width
	node      *Paint
	blob      []byte
}

// Field is one field of a paint.
type Field struct {
	b    []byte
	size int // 3 or 4 for an offset field
	node *Paint
	blob []byte
}

// B8, B16 and B32 are fixed-size integer fields.
func B8(v int) Field  { return Field{b: []byte{byte(v)}} }
func B16(v int) Field { return Field{b: u16(v & 0xFFFF)} }
func B32(v int) Field { return Field{b: u32(v)} }

// Child24 is an Offset24 to another paint.
func Child24(p *Paint) Field { return Field{size: 3, node: p} }

// Blob24 and Blob32 are Offset24 and Offset32 fields to raw bytes (a colour
// line, an affine matrix).
func Blob24(b []byte) Field { return Field{size: 3, blob: b} }
func Blob32(b []byte) Field { return Field{size: 4, blob: b} }

// NewPaint returns a paint of the given format with the fields in order.
func NewPaint(format int, fields ...Field) *Paint {
	p := &Paint{body: []byte{byte(format)}}
	for _, f := range fields {
		if f.size != 0 {
			p.subs = append(p.subs, paintSub{len(p.body), f.size, f.node, f.blob})
			p.body = append(p.body, make([]byte, f.size)...)
			continue
		}
		p.body = append(p.body, f.b...)
	}
	return p
}

// Encode returns the paint followed by its sub-objects, offsets filled in.
func (p *Paint) Encode() []byte {
	out := append([]byte(nil), p.body...)
	for _, s := range p.subs {
		off := len(out)
		if s.node != nil {
			out = append(out, s.node.Encode()...)
		} else {
			out = append(out, s.blob...)
		}
		if s.size == 3 {
			out[s.pos], out[s.pos+1], out[s.pos+2] = byte(off>>16), byte(off>>8), byte(off)
		} else {
			copy(out[s.pos:], u32(off))
		}
	}
	return out
}

// ColorLine encodes a colour line; each stop is {offset, paletteIndex,
// alpha} in raw F2Dot14 and palette units, plus a variation base for a
// variable line.
func ColorLine(extend int, isVar bool, stops ...[]int) []byte {
	b := cat([]byte{byte(extend)}, u16(len(stops)))
	for _, s := range stops {
		b = cat(b, u16(s[0]&0xFFFF), u16(s[1]), u16(s[2]&0xFFFF))
		if isVar {
			b = cat(b, u32(s[3]))
		}
	}
	return b
}

// Affine2x3 encodes six 16.16 values, then a variation base when varBase >= 0.
func Affine2x3(v [6]int, varBase int) []byte {
	var b []byte
	for _, x := range v {
		b = cat(b, u32(x))
	}
	if varBase >= 0 {
		b = cat(b, u32(varBase))
	}
	return b
}

// ClipSpec is one clip record of a COLR table; VarBase < 0 makes a format 1 box.
type ClipSpec struct {
	First, Last int
	MinX, MinY  int
	MaxX, MaxY  int
	VarBase     int
}

// BasePaint is one entry of a COLR BaseGlyphList.
type BasePaint struct {
	Glyph int
	Paint *Paint
}

// V0Base is one COLR version 0 base glyph with its layers {glyph, palette}.
type V0Base struct {
	Glyph  int
	Layers [][2]int
}

// COLRSpec describes a COLR table.
type COLRSpec struct {
	V0       []V0Base
	V1       []BasePaint
	Layers   []*Paint
	Clips    []ClipSpec
	VarMap   []byte
	Store    []byte
	Version1 bool // write the version 1 header even with no v1 data
}

// COLR builds the table.
func COLR(s COLRSpec) []byte {
	v1 := s.Version1 || len(s.V1) > 0 || len(s.Layers) > 0 || len(s.Clips) > 0 || s.Store != nil
	hdr := 14
	if v1 {
		hdr = 34
	}
	var baseRecs, layerRecs []byte
	nLayerRecs := 0
	for _, b := range s.V0 {
		baseRecs = cat(baseRecs, u16(b.Glyph), u16(nLayerRecs), u16(len(b.Layers)))
		for _, l := range b.Layers {
			layerRecs = cat(layerRecs, u16(l[0]), u16(l[1]))
			nLayerRecs++
		}
	}
	pos := hdr
	baseOff := pos
	pos += len(baseRecs)
	layerOff := pos
	pos += len(layerRecs)
	body := cat(baseRecs, layerRecs)
	h := cat(u16(b2i(v1)), u16(len(s.V0)), u32(baseOff), u32(layerOff), u16(nLayerRecs))
	if !v1 {
		return cat(h, body)
	}
	var baseList, layerList, clipList []byte
	var baseListOff, layerListOff, clipListOff, mapOff, storeOff int
	if len(s.V1) > 0 {
		recs := u32(len(s.V1))
		var paints []byte
		start := 4 + 6*len(s.V1)
		for _, bp := range s.V1 {
			recs = cat(recs, u16(bp.Glyph), u32(start+len(paints)))
			paints = cat(paints, bp.Paint.Encode())
		}
		baseList = cat(recs, paints)
		baseListOff = pos
		pos += len(baseList)
	}
	if len(s.Layers) > 0 {
		offs := u32(len(s.Layers))
		var paints []byte
		start := 4 + 4*len(s.Layers)
		for _, p := range s.Layers {
			offs = cat(offs, u32(start+len(paints)))
			paints = cat(paints, p.Encode())
		}
		layerList = cat(offs, paints)
		layerListOff = pos
		pos += len(layerList)
	}
	if len(s.Clips) > 0 {
		recs := cat([]byte{1}, u32(len(s.Clips)))
		var boxes []byte
		start := 5 + 7*len(s.Clips)
		for _, c := range s.Clips {
			off := start + len(boxes)
			recs = cat(recs, u16(c.First), u16(c.Last), []byte{byte(off >> 16), byte(off >> 8), byte(off)})
			if c.VarBase >= 0 {
				boxes = cat(boxes, []byte{2}, u16(c.MinX&0xFFFF), u16(c.MinY&0xFFFF), u16(c.MaxX&0xFFFF), u16(c.MaxY&0xFFFF), u32(c.VarBase))
			} else {
				boxes = cat(boxes, []byte{1}, u16(c.MinX&0xFFFF), u16(c.MinY&0xFFFF), u16(c.MaxX&0xFFFF), u16(c.MaxY&0xFFFF))
			}
		}
		clipList = cat(recs, boxes)
		clipListOff = pos
		pos += len(clipList)
	}
	if s.VarMap != nil {
		mapOff = pos
		pos += len(s.VarMap)
	}
	if s.Store != nil {
		storeOff = pos
	}
	h = cat(h, u32(baseListOff), u32(layerListOff), u32(clipListOff), u32(mapOff), u32(storeOff))
	return cat(h, body, baseList, layerList, clipList, s.VarMap, s.Store)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CPAL builds a palette table. Palettes hold {r, g, b, a} entries; all must
// have the same length. A non-nil types makes version 1 with those flags.
func CPAL(palettes [][][4]byte, types []int) []byte {
	n := 0
	if len(palettes) > 0 {
		n = len(palettes[0])
	}
	total := n * len(palettes)
	v := 0
	hdr := 12 + 2*len(palettes)
	if types != nil {
		v = 1
		hdr += 12
	}
	b := cat(u16(v), u16(n), u16(len(palettes)), u16(total), u32(hdr))
	for i := range palettes {
		b = cat(b, u16(i*n))
	}
	if types != nil {
		typesOff := hdr + 4*total
		b = cat(b, u32(typesOff), u32(0), u32(0))
	}
	for _, p := range palettes {
		for _, c := range p {
			b = cat(b, []byte{c[2], c[1], c[0], c[3]}) // stored as BGRA
		}
	}
	for _, t := range types {
		b = cat(b, u32(t))
	}
	return b
}

// SbixGlyph is one glyph record of an sbix strike. Type is the four-letter
// graphic type ("png ", "jpg ", "tiff", "dupe", "mask").
type SbixGlyph struct {
	X, Y int
	Type string
	Data []byte
}

// SbixStrike is one strike of an sbix table.
type SbixStrike struct {
	Ppem, PPI int
	Glyphs    map[int]SbixGlyph
}

// Sbix builds an sbix table for a font of numGlyphs glyphs.
func Sbix(numGlyphs int, strikes ...SbixStrike) []byte {
	b := cat(u16(1), u16(1), u32(len(strikes)))
	pos := 8 + 4*len(strikes)
	var body []byte
	for _, s := range strikes {
		b = cat(b, u32(pos+len(body)))
		hdr := 4 + 4*(numGlyphs+1)
		offs := cat(u16(s.Ppem), u16(s.PPI))
		var data []byte
		for g := 0; g <= numGlyphs; g++ {
			offs = cat(offs, u32(hdr+len(data)))
			if r, ok := s.Glyphs[g]; ok && g < numGlyphs {
				data = cat(data, u16(r.X&0xFFFF), u16(r.Y&0xFFFF), []byte(r.Type), r.Data)
			}
		}
		body = cat(body, offs, data)
	}
	return cat(b, body)
}

// CBGlyph is one glyph of a CBDT subtable. Width and height are pixels.
type CBGlyph struct {
	ID                 int
	Width, Height      int
	BearingX, BearingY int
	Advance            int
	PNG                []byte
}

// CBSub is one index subtable with its glyphs. First is the first glyph ID
// of formats 1, 2 and 3 (glyphs are consecutive from it); formats 4 and 5
// list their glyphs by ID. Formats 2 and 5 store equal-sized images with
// the metrics of Glyphs[0] in the index.
type CBSub struct {
	IndexFormat int
	ImageFormat int // 17, 18 or 19
	First       int
	Glyphs      []CBGlyph
}

// CBStrike is one strike of CBLC.
type CBStrike struct {
	PpemX, PpemY int
	Subs         []CBSub
}

func cbImage(format int, g CBGlyph) []byte {
	switch format {
	case 17:
		return cat([]byte{byte(g.Height), byte(g.Width), byte(g.BearingX), byte(g.BearingY), byte(g.Advance)}, u32(len(g.PNG)), g.PNG)
	case 18:
		return cat([]byte{byte(g.Height), byte(g.Width), byte(g.BearingX), byte(g.BearingY), byte(g.Advance), 0, 0, 0}, u32(len(g.PNG)), g.PNG)
	}
	return cat(u32(len(g.PNG)), g.PNG)
}

// CBLCCBDT builds the CBLC and CBDT tables for the strikes.
func CBLCCBDT(strikes ...CBStrike) (cblc, cbdt []byte) {
	cbdt = cat(u16(3), u16(0))
	sizes := cat(u16(3), u16(0), u32(len(strikes)))
	var tables []byte
	tablesStart := 8 + 48*len(strikes)
	for _, s := range strikes {
		// index subtable array, then the subtables
		arr := make([]byte, 0, 8*len(s.Subs))
		var subs []byte
		arrSize := 8 * len(s.Subs)
		minG, maxG := 0xFFFF, 0
		for _, sub := range s.Subs {
			first, last := sub.First, sub.First+len(sub.Glyphs)-1
			if sub.IndexFormat == 4 || sub.IndexFormat == 5 {
				first, last = sub.Glyphs[0].ID, sub.Glyphs[len(sub.Glyphs)-1].ID
			}
			minG, maxG = min(minG, first), max(maxG, last)
			arr = cat(arr, u16(first), u16(last), u32(arrSize+len(subs)))
			imgOff := len(cbdt)
			var imgs []byte
			var offs []int
			for _, g := range sub.Glyphs {
				offs = append(offs, len(imgs))
				imgs = cat(imgs, cbImage(sub.ImageFormat, g))
			}
			offs = append(offs, len(imgs))
			cbdt = cat(cbdt, imgs)
			hdr := cat(u16(sub.IndexFormat), u16(sub.ImageFormat), u32(imgOff))
			big := func(g CBGlyph) []byte {
				return []byte{byte(g.Height), byte(g.Width), byte(g.BearingX), byte(g.BearingY), byte(g.Advance), 0, 0, 0}
			}
			switch sub.IndexFormat {
			case 1, 3:
				body := []byte{}
				for _, o := range offs {
					if sub.IndexFormat == 1 {
						body = cat(body, u32(o))
					} else {
						body = cat(body, u16(o))
					}
				}
				subs = cat(subs, hdr, body)
			case 2:
				subs = cat(subs, hdr, u32(offs[1]-offs[0]), big(sub.Glyphs[0]))
			case 4:
				body := u32(len(sub.Glyphs))
				for i, g := range sub.Glyphs {
					body = cat(body, u16(g.ID), u16(offs[i]))
				}
				body = cat(body, u16(0), u16(offs[len(offs)-1]))
				subs = cat(subs, hdr, body)
			case 5:
				body := cat(u32(offs[1]-offs[0]), big(sub.Glyphs[0]), u32(len(sub.Glyphs)))
				for _, g := range sub.Glyphs {
					body = cat(body, u16(g.ID))
				}
				subs = cat(subs, hdr, body)
			}
		}
		rec := cat(u32(tablesStart+len(tables)), u32(len(arr)+len(subs)), u32(len(s.Subs)), u32(0), make([]byte, 24),
			u16(minG), u16(maxG), []byte{byte(s.PpemX), byte(s.PpemY), 32, 1})
		sizes = cat(sizes, rec)
		tables = cat(tables, arr, subs)
	}
	return cat(sizes, tables), cbdt
}

// SVGDoc is one document of an SVG table covering glyphs First to Last.
type SVGDoc struct {
	First, Last int
	Data        []byte
}

// SVG builds an SVG table.
func SVG(docs ...SVGDoc) []byte {
	list := u16(len(docs))
	var body []byte
	start := 2 + 12*len(docs)
	for _, d := range docs {
		list = cat(list, u16(d.First), u16(d.Last), u32(start+len(body)), u32(len(d.Data)))
		body = cat(body, d.Data)
	}
	return cat(u16(0), u32(10), u32(0), list, body)
}

// Ligature is one GSUB ligature: the component glyphs, first included, and
// the glyph they become.
type Ligature struct {
	Components []int
	To         int
}

// GSUBLigatures builds a GSUB table with one ligature lookup under the
// ccmp feature of the default script.
func GSUBLigatures(ligs ...Ligature) []byte {
	firsts := map[int][]Ligature{}
	var keys []int
	for _, l := range ligs {
		if _, ok := firsts[l.Components[0]]; !ok {
			keys = append(keys, l.Components[0])
		}
		firsts[l.Components[0]] = append(firsts[l.Components[0]], l)
	}
	sort.Ints(keys)
	cov := cat(u16(1), u16(len(keys)))
	for _, k := range keys {
		cov = cat(cov, u16(k))
	}
	covOff := 6 + 2*len(keys)
	sub := cat(u16(1), u16(covOff), u16(len(keys)))
	var sets []byte
	base := covOff + len(cov)
	for _, k := range keys {
		sub = cat(sub, u16(base+len(sets)))
		set := u16(len(firsts[k]))
		var lb []byte
		setHdr := 2 + 2*len(firsts[k])
		for _, l := range firsts[k] {
			set = cat(set, u16(setHdr+len(lb)))
			lb = cat(lb, u16(l.To), u16(len(l.Components)))
			for _, c := range l.Components[1:] {
				lb = cat(lb, u16(c))
			}
		}
		sets = cat(sets, set, lb)
	}
	subtable := cat(sub, cov, sets)
	lookup := cat(u16(4), u16(0), u16(1), u16(8), subtable)
	lookupList := cat(u16(1), u16(4), lookup)
	feature := cat(u16(0), u16(1), u16(0))
	featureList := cat(u16(1), []byte("ccmp"), u16(8), feature)
	langSys := cat(u16(0), u16(0xFFFF), u16(1), u16(0))
	script := cat(u16(4), u16(0), langSys)
	scriptList := cat(u16(1), []byte("DFLT"), u16(8), script)
	hdr := 10
	return cat(u16(1), u16(0), u16(hdr), u16(hdr+len(scriptList)), u16(hdr+len(scriptList)+len(featureList)), scriptList, featureList, lookupList)
}
