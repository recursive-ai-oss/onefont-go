package webfont

import (
	"encoding/binary"
	"sort"

	"recursiveai.org/go/onefont/internal/brotli"
)

// knownTags are the tags the table directory's flag byte stands for
// (WOFF2 section 4.1); index 63 means an explicit tag follows.
var knownTags = [63]string{
	"cmap", "head", "hhea", "hmtx", "maxp", "name", "OS/2", "post", "cvt ", "fpgm", "glyf", "loca", "prep", "CFF ", "VORG", "EBDT",
	"EBLC", "gasp", "hdmx", "kern", "LTSH", "PCLT", "VDMX", "vhea", "vmtx", "BASE", "GDEF", "GPOS", "GSUB", "EBSC", "JSTF", "MATH",
	"CBDT", "CBLC", "COLR", "CPAL", "SVG ", "sbix", "acnt", "avar", "bdat", "bloc", "bsln", "cvar", "fdsc", "feat", "fmtx", "fvar",
	"gvar", "hsty", "just", "lcar", "mort", "morx", "opbd", "prop", "trak", "Zapf", "Silf", "Glat", "Gloc", "Feat", "Sill",
}

func tagOf(s string) uint32 {
	return uint32(s[0])<<24 | uint32(s[1])<<16 | uint32(s[2])<<8 | uint32(s[3])
}

var (
	tagGlyf = tagOf("glyf")
	tagLoca = tagOf("loca")
	tagHmtx = tagOf("hmtx")
	tagHead = tagOf("head")
	tagHhea = tagOf("hhea")
)

// reader reads the header and directory of a WOFF2 file. A read past the end
// sets bad, which the caller checks once per structure.
type reader struct {
	b   []byte
	pos int
	bad bool
}

func (r *reader) u8() int {
	if r.pos >= len(r.b) {
		r.bad = true
		return 0
	}
	v := r.b[r.pos]
	r.pos++
	return int(v)
}

func (r *reader) u32() uint32 {
	if len(r.b)-r.pos < 4 {
		r.bad = true
		r.pos = len(r.b)
		return 0
	}
	v := binary.BigEndian.Uint32(r.b[r.pos:])
	r.pos += 4
	return v
}

// base128 reads a UIntBase128 (WOFF2 section 3.1).
func (r *reader) base128() uint32 {
	var acc uint32
	for i := 0; i < 5; i++ {
		b := r.u8()
		if i == 0 && b == 0x80 || acc&0xFE000000 != 0 {
			r.bad = true
			return 0
		}
		acc = acc<<7 | uint32(b&0x7F)
		if b&0x80 == 0 {
			return acc
		}
	}
	r.bad = true
	return 0
}

// u255 reads a 255UInt16 (WOFF2 section 3.1).
func (r *reader) u255() int {
	switch c := r.u8(); c {
	case 253:
		hi := r.u8()
		return hi<<8 | r.u8()
	case 255:
		return 253 + r.u8()
	case 254:
		return 506 + r.u8()
	default:
		return c
	}
}

type entry struct {
	tag         uint32
	transformed bool
	length      int // bytes in the decompressed stream
	origLength  int
	data        []byte // the table as it will be in the font
}

func unwrapWOFF2(data []byte, maxOut int) ([]byte, error) {
	if len(data) < 48 {
		return nil, invalid("WOFF2 header outside the file")
	}
	flavor := be32(data, 4)
	length := int(be32(data, 8))
	numTables := be16(data, 12)
	compSize := int(be32(data, 20))
	metaOff, metaLen := int(be32(data, 28)), int(be32(data, 32))
	privOff, privLen := int(be32(data, 40)), int(be32(data, 44))
	if length > len(data) || length < 48 {
		return nil, invalid("WOFF2 length does not fit the file")
	}
	data = data[:length]
	if numTables == 0 {
		return nil, invalid("WOFF2 has no tables")
	}
	r := &reader{b: data, pos: 48}
	entries := make([]entry, numTables)
	total := 0
	for i := range entries {
		e := &entries[i]
		flags := r.u8()
		idx, ver := flags&63, flags>>6
		if idx == 63 {
			e.tag = r.u32()
		} else {
			e.tag = tagOf(knownTags[idx])
		}
		e.origLength = int(r.base128())
		switch e.tag {
		case tagGlyf, tagLoca:
			if ver != 0 && ver != 3 {
				return nil, invalid("unknown glyf or loca transform")
			}
			e.transformed = ver == 0
		case tagHmtx:
			if ver > 1 {
				return nil, invalid("unknown hmtx transform")
			}
			e.transformed = ver == 1
		default:
			if ver != 0 {
				return nil, invalid("unknown table transform")
			}
		}
		e.length = e.origLength
		if e.transformed {
			e.length = int(r.base128())
			if e.tag == tagLoca && e.length != 0 {
				return nil, invalid("transformed loca has a length")
			}
		}
		if r.bad {
			return nil, invalid("WOFF2 table directory outside the file")
		}
		total += e.length
		if total > maxOut || e.origLength > maxOut || total < 0 {
			return nil, ErrTooLarge
		}
	}
	// The collection directory, when the file holds a collection.
	var fonts []collFont
	var ttcVersion uint32
	if flavor == tagTTCF {
		ttcVersion = r.u32()
		nf := r.u255()
		if nf == 0 {
			return nil, invalid("empty collection")
		}
		for i := 0; i < nf; i++ {
			f := collFont{}
			nt := r.u255()
			f.flavor = r.u32()
			for j := 0; j < nt; j++ {
				k := r.u255()
				if k >= numTables {
					return nil, invalid("collection table index out of range")
				}
				f.tables = append(f.tables, k)
			}
			if r.bad {
				return nil, invalid("collection directory outside the file")
			}
			fonts = append(fonts, f)
		}
	}
	_ = ttcVersion

	// The compressed data block.
	if compSize < 0 || compSize > len(data)-r.pos {
		return nil, invalid("WOFF2 compressed data outside the file")
	}
	stream, err := brotli.Decode(data[r.pos:r.pos+compSize], total)
	if err != nil {
		return nil, wrapBrotli(err)
	}
	if len(stream) != total {
		return nil, invalid("decompressed data does not match the table directory")
	}
	end := r.pos + compSize
	if err := checkBlocks(len(data), end, metaOff, metaLen, privOff, privLen); err != nil {
		return nil, err
	}

	// Slice the tables out of the stream and reverse the transforms.
	pos := 0
	for i := range entries {
		e := &entries[i]
		e.data = stream[pos : pos+e.length]
		pos += e.length
	}
	budget := maxOut
	if err := reconstruct(entries, &budget); err != nil {
		return nil, err
	}

	if flavor != tagTTCF {
		tables := make([]table, len(entries))
		for i, e := range entries {
			tables[i] = table{tag: e.tag, data: e.data}
		}
		if err := finishTables(tables); err != nil {
			return nil, err
		}
		out := buildSfnt(flavor, tables)
		setHeadAdjustment(out, tables)
		if len(out) > maxOut {
			return nil, ErrTooLarge
		}
		return out, nil
	}
	return buildCollection(entries, fonts, maxOut)
}

type collFont struct {
	flavor uint32
	tables []int
}

// checkBlocks verifies that the compressed data, the metadata and the private
// data follow each other in the file with no gaps beyond padding to four
// bytes (WOFF2 sections 3 and 6).
func checkBlocks(fileLen, dataEnd, metaOff, metaLen, privOff, privLen int) error {
	pos := dataEnd
	align := func(p int) int { return (p + 3) &^ 3 }
	if metaLen > 0 {
		if metaOff < pos || metaOff > align(pos) || metaOff > fileLen || metaLen > fileLen-metaOff {
			return invalid("WOFF2 metadata block misplaced")
		}
		pos = metaOff + metaLen
	}
	if privLen > 0 {
		if privOff < pos || privOff > align(pos) || privOff > fileLen || privLen > fileLen-privOff {
			return invalid("WOFF2 private data block misplaced")
		}
		pos = privOff + privLen
	}
	if fileLen < pos || fileLen > align(pos) {
		return invalid("WOFF2 file has data after its last block")
	}
	return nil
}

// reconstruct reverses the glyf, loca and hmtx transforms in place: after it,
// every entry's data is the table as the font holds it.
func reconstruct(entries []entry, budget *int) error {
	gi, li, hi := -1, -1, -1
	for i, e := range entries {
		switch e.tag {
		case tagGlyf:
			gi = i
		case tagLoca:
			li = i
		case tagHmtx:
			hi = i
		}
	}
	var xMin []int16
	if gi >= 0 && entries[gi].transformed {
		if li < 0 || !entries[li].transformed {
			return invalid("transformed glyf without a transformed loca")
		}
		g, err := reconstructGlyf(entries[gi].data, budget)
		if err != nil {
			return err
		}
		if want := (g.numGlyphs + 1) * (2 + 2*g.indexFormat); entries[li].origLength != want {
			return invalid("loca length does not match the glyph count")
		}
		entries[gi].data, entries[li].data, xMin = g.glyf, g.loca, g.xMin
	} else if li >= 0 && entries[li].transformed {
		return invalid("transformed loca without a transformed glyf")
	}
	if hi >= 0 && entries[hi].transformed {
		if xMin == nil {
			return invalid("transformed hmtx needs a transformed glyf")
		}
		var hhea []byte
		for _, e := range entries {
			if e.tag == tagHhea {
				hhea = e.data
			}
		}
		h, err := reconstructHmtx(entries[hi].data, hhea, xMin)
		if err != nil {
			return err
		}
		if len(h) > *budget {
			return ErrTooLarge
		}
		*budget -= len(h)
		entries[hi].data = h
	}
	return nil
}

func wrapBrotli(err error) error {
	// The decoder is given the size the table directory promises, which the
	// caller's limit has already approved; a longer stream contradicts the
	// directory.
	if err == brotli.ErrTooLarge {
		return invalid("decompressed data is longer than the table directory says")
	}
	return invalid("Brotli data: " + err.Error())
}

// finishTables sorts the tables by tag, rejects duplicates and computes
// their checksums.
func finishTables(tables []table) error {
	sort.Slice(tables, func(i, j int) bool { return tables[i].tag < tables[j].tag })
	for i := range tables {
		if i > 0 && tables[i].tag == tables[i-1].tag {
			return invalid("duplicate table tag")
		}
		d := tables[i].data
		if tables[i].tag == tagHead && len(d) >= 12 {
			// The adjustment is zero while the table is summed.
			c := append([]byte(nil), d...)
			binary.BigEndian.PutUint32(c[8:], 0)
			tables[i].checksum = checksum(c)
		} else {
			tables[i].checksum = checksum(d)
		}
	}
	return nil
}

// setHeadAdjustment stores the head table's checkSumAdjustment in a built
// sfnt: 0xB1B0AFBA minus the sum of the whole font (OpenType "head").
func setHeadAdjustment(out []byte, tables []table) {
	n := len(tables)
	for i := 0; i < n; i++ {
		r := out[12+16*i:]
		if be32(r, 0) == tagHead && int(be32(r, 12)) >= 12 {
			off := int(be32(r, 8))
			binary.BigEndian.PutUint32(out[off+8:], 0)
			binary.BigEndian.PutUint32(out[off+8:], 0xB1B0AFBA-checksum(out))
			return
		}
	}
}

// buildCollection writes a TrueType collection: the header, one offset table
// per font and each table once.
func buildCollection(entries []entry, fonts []collFont, maxOut int) ([]byte, error) {
	// Checksums and the shared tables' positions.
	tables := make([]table, len(entries))
	for i, e := range entries {
		tables[i] = table{tag: e.tag, data: e.data}
		d := e.data
		if e.tag == tagHead && len(d) >= 12 {
			c := append([]byte(nil), d...)
			binary.BigEndian.PutUint32(c[8:], 0)
			tables[i].checksum = checksum(c)
		} else {
			tables[i].checksum = checksum(d)
		}
	}
	nf := len(fonts)
	size := 12 + 4*nf
	for _, f := range fonts {
		size += 12 + 16*len(f.tables)
	}
	dataStart := size
	offsets := make([]int, len(tables))
	for i := range tables {
		offsets[i] = -1
	}
	for _, f := range fonts {
		for _, k := range f.tables {
			if offsets[k] < 0 {
				offsets[k] = size
				size += (len(tables[k].data) + 3) &^ 3
				if size > maxOut || size < 0 {
					return nil, ErrTooLarge
				}
			}
		}
	}
	_ = dataStart
	out := make([]byte, 12+4*nf, size)
	binary.BigEndian.PutUint32(out, tagTTCF)
	binary.BigEndian.PutUint32(out[4:], 0x00010000)
	binary.BigEndian.PutUint32(out[8:], uint32(nf))
	pos := 12 + 4*nf
	for i, f := range fonts {
		binary.BigEndian.PutUint32(out[12+4*i:], uint32(pos))
		pos += 12 + 16*len(f.tables)
	}
	for _, f := range fonts {
		ts := append([]int(nil), f.tables...)
		sort.Slice(ts, func(a, b int) bool { return tables[ts[a]].tag < tables[ts[b]].tag })
		n := len(ts)
		pow, log := 1, 0
		for pow*2 <= n {
			pow, log = pow*2, log+1
		}
		hdr := make([]byte, 12, 12+16*n)
		binary.BigEndian.PutUint32(hdr, f.flavor)
		binary.BigEndian.PutUint16(hdr[4:], uint16(n))
		binary.BigEndian.PutUint16(hdr[6:], uint16(pow*16))
		binary.BigEndian.PutUint16(hdr[8:], uint16(log))
		binary.BigEndian.PutUint16(hdr[10:], uint16(n*16-pow*16))
		for k, t := range ts {
			if k > 0 && tables[t].tag == tables[ts[k-1]].tag {
				return nil, invalid("duplicate table tag in a collection font")
			}
			hdr = binary.BigEndian.AppendUint32(hdr, tables[t].tag)
			hdr = binary.BigEndian.AppendUint32(hdr, tables[t].checksum)
			hdr = binary.BigEndian.AppendUint32(hdr, uint32(offsets[t]))
			hdr = binary.BigEndian.AppendUint32(hdr, uint32(len(tables[t].data)))
		}
		out = append(out, hdr...)
	}
	done := make([]bool, len(tables))
	for _, f := range fonts {
		for _, k := range f.tables {
			if done[k] {
				continue
			}
			done[k] = true
			out = append(out, tables[k].data...)
			for len(out)%4 != 0 {
				out = append(out, 0)
			}
		}
	}
	// The adjustment of the whole file goes in every head table.
	adj := uint32(0)
	heads := []int{}
	for i, t := range tables {
		if t.tag == tagHead && len(t.data) >= 12 && offsets[i] >= 0 {
			binary.BigEndian.PutUint32(out[offsets[i]+8:], 0)
			heads = append(heads, i)
		}
	}
	adj = 0xB1B0AFBA - checksum(out)
	for _, i := range heads {
		binary.BigEndian.PutUint32(out[offsets[i]+8:], adj)
	}
	return out, nil
}
