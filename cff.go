package onefont

import (
	"math"
	"sync"

	"recursiveai.org/go/onefont/internal/varstore"
)

// cffIndex is a CFF INDEX (Adobe TN #5176, "INDEX Data"): a count, an offset
// size, count+1 offsets, then the objects.
type cffIndex struct {
	data    []byte // whole CFF table
	count   int
	offSize int
	offs    int // position of the offset array
	base    int // position the offsets are relative to (one before the data)
}

// parseIndex reads an INDEX at off and returns it with the offset just past it.
func parseIndex(data []byte, off int) (cffIndex, int, error) { return parseIndexN(data, off, 2) }

// parseIndexN reads an INDEX whose count is countSize bytes: 2 in CFF, 4 in
// CFF2 (TN #5177 CFF2 "INDEX Data").
func parseIndexN(data []byte, off, countSize int) (cffIndex, int, error) {
	if !have(data, off, countSize) {
		return cffIndex{}, 0, invalid("CFF", "INDEX outside the table")
	}
	count := u16(data, off)
	if countSize == 4 {
		count = u32(data, off)
	}
	if count == 0 {
		return cffIndex{data: data}, off + countSize, nil
	}
	if !have(data, off, countSize+1) {
		return cffIndex{}, 0, invalid("CFF", "INDEX outside the table")
	}
	osz := u8(data, off+countSize)
	if osz < 1 || osz > 4 {
		return cffIndex{}, 0, invalid("CFF", "INDEX offset size outside 1 to 4")
	}
	offs := off + countSize + 1
	if !have(data, offs, (count+1)*osz) {
		return cffIndex{}, 0, invalid("CFF", "INDEX offsets outside the table")
	}
	ix := cffIndex{data: data, count: count, offSize: osz, offs: offs, base: offs + (count+1)*osz - 1}
	end := ix.base + ix.offset(count)
	if ix.offset(count) < 1 || end > len(data) {
		return cffIndex{}, 0, invalid("CFF", "INDEX data outside the table")
	}
	return ix, end, nil
}

func (ix *cffIndex) offset(i int) int {
	p := ix.offs + i*ix.offSize
	v := 0
	for k := range ix.offSize {
		v = v<<8 | u8(ix.data, p+k)
	}
	return v
}

// get returns object i, or ok false when i or its offsets are out of range.
func (ix *cffIndex) get(i int) ([]byte, bool) {
	if i < 0 || i >= ix.count {
		return nil, false
	}
	a, b := ix.offset(i), ix.offset(i+1)
	if a < 1 || b < a || !have(ix.data, ix.base+a, b-a) {
		return nil, false
	}
	return ix.data[ix.base+a : ix.base+b : ix.base+b], true
}

// cffPrivate holds what a charstring needs from a Private DICT.
type cffPrivate struct {
	subrs   cffIndex
	vsindex int // CFF2: the item variation data subtable the charstrings start with
}

// cffFont is the parsed header structure of a CFF table.
type cffFont struct {
	data        []byte
	gsubrs      cffIndex
	charstrings cffIndex
	privs       []cffPrivate // one for a name-keyed font, one per FD for CID-keyed
	fdSelect    []byte       // nil for a name-keyed font
	cff2        bool
	store       *varstore.Store // CFF2 variation store, or nil
}

// DICT operators (TN #5176, "DICT Data"); two-byte operators are 1200 + b1.
const (
	dictCharStrings = 17
	dictPrivate     = 18
	dictSubrs       = 19
	dictVsindex     = 22
	dictVStore      = 24
	dictROS         = 1230
	dictFDArray     = 1236
	dictFDSelect    = 1237
)

var dictArgs = sync.Pool{New: func() any { return new([513]float64) }}

// walkDict calls fn for each operator with its operands. Operand stacks are
// limited to 48 entries as the specification says.
func walkDict(b []byte, fn func(op int, args []float64)) error {
	// CFF2 allows 513 operands, CFF 48. The slice goes to fn, so a local
	// array would move to the heap on every call (4 KiB each): keep the
	// stacks in a pool.
	ap := dictArgs.Get().(*[513]float64)
	defer dictArgs.Put(ap)
	args := ap[:]
	n := 0
	for i := 0; i < len(b); {
		c := int(b[i])
		i++
		switch {
		case c <= 24:
			op := c
			if c == 12 {
				if i >= len(b) {
					return invalid("CFF", "DICT operator cut short")
				}
				op = 1200 + int(b[i])
				i++
			}
			fn(op, args[:n])
			n = 0
		case c == 28 || c == 29 || c == 30 || (c >= 32 && c != 255):
			if n == len(args) {
				return invalid("CFF", "DICT operand stack overflow")
			}
			var v float64
			switch {
			case c == 28:
				if i+2 > len(b) {
					return invalid("CFF", "DICT operand cut short")
				}
				v = float64(int16(u16(b, i)))
				i += 2
			case c == 29:
				if i+4 > len(b) {
					return invalid("CFF", "DICT operand cut short")
				}
				v = float64(int32(u32(b, i)))
				i += 4
			case c == 30:
				v, i = dictReal(b, i)
			case c <= 246:
				v = float64(c - 139)
			case c <= 250:
				if i >= len(b) {
					return invalid("CFF", "DICT operand cut short")
				}
				v = float64((c-247)*256 + int(b[i]) + 108)
				i++
			default:
				if i >= len(b) {
					return invalid("CFF", "DICT operand cut short")
				}
				v = float64(-(c-251)*256 - int(b[i]) - 108)
				i++
			}
			args[n] = v
			n++
		default:
			return invalid("CFF", "reserved DICT byte")
		}
	}
	return nil
}

// dictReal decodes a packed-nibble real number (TN #5176, Table 5). Only
// plain decimals matter for the offsets and sizes read here, so exponent
// forms are decoded with a bounded loop and malformed ones give 0.
func dictReal(b []byte, i int) (float64, int) {
	var sb [32]byte
	n := 0
	put := func(c byte) {
		if n < len(sb) {
			sb[n] = c
			n++
		}
	}
	for done := false; !done && i < len(b); i++ {
		for _, nib := range [2]byte{b[i] >> 4, b[i] & 15} {
			switch {
			case nib <= 9:
				put('0' + nib)
			case nib == 10:
				put('.')
			case nib == 11:
				put('E')
			case nib == 12:
				put('E')
				put('-')
			case nib == 14:
				put('-')
			case nib == 15:
				done = true
			}
			if done {
				break
			}
		}
	}
	return parseSimpleFloat(sb[:n]), i
}

// parseSimpleFloat parses [-]digits[.digits][E[-]digits] without allocating.
func parseSimpleFloat(s []byte) float64 {
	neg := false
	i := 0
	if i < len(s) && s[i] == '-' {
		neg = true
		i++
	}
	v, scale := 0.0, 0.0
	for ; i < len(s) && s[i] != 'E'; i++ {
		switch {
		case s[i] == '.':
			if scale != 0 {
				return 0
			}
			scale = 1
		case s[i] >= '0' && s[i] <= '9':
			v = v*10 + float64(s[i]-'0')
			if scale != 0 {
				scale *= 10
			}
		default:
			return 0
		}
	}
	if scale != 0 {
		v /= scale
	}
	if i < len(s) && s[i] == 'E' {
		i++
		eneg := false
		if i < len(s) && s[i] == '-' {
			eneg = true
			i++
		}
		e := 0
		for ; i < len(s) && s[i] >= '0' && s[i] <= '9' && e < 400; i++ {
			e = e*10 + int(s[i]-'0')
		}
		if eneg {
			e = -e
		}
		v *= math.Pow(10, float64(e))
	}
	if neg {
		v = -v
	}
	return v
}

// parsePrivate reads a Private DICT's local subroutine INDEX.
func parsePrivate(data []byte, size, off, countSize int) (cffPrivate, error) {
	if size < 0 || !have(data, off, size) {
		return cffPrivate{}, invalid("CFF", "Private DICT outside the table")
	}
	subrs, vsindex := -1, 0
	err := walkDict(data[off:off+size], func(op int, a []float64) {
		if len(a) == 0 {
			return
		}
		switch op {
		case dictSubrs:
			subrs = int(a[len(a)-1])
		case dictVsindex:
			vsindex = int(a[len(a)-1])
		}
	})
	if err != nil {
		return cffPrivate{}, err
	}
	p := cffPrivate{vsindex: max(vsindex, 0)}
	if subrs > 0 { // offset is relative to the start of the Private DICT
		ix, _, err := parseIndexN(data, off+subrs, countSize)
		if err != nil {
			return cffPrivate{}, err
		}
		p.subrs = ix
	}
	return p, nil
}

// A dictReader reads the Font and Private DICTs of one table. The format lets
// them share bytes, so a small table could name one long DICT hundreds of
// times: a Private DICT named again is not read again, and all that are read
// come to no more than twice the table and 64 KiB, which DICTs that lie side
// by side never reach.
type dictReader struct {
	data []byte
	left int
	seen map[[2]int]cffPrivate
}

func newDictReader(d []byte) *dictReader {
	return &dictReader{data: d, left: 2*len(d) + 1<<16, seen: map[[2]int]cffPrivate{}}
}

func (r *dictReader) take(n int) bool {
	r.left -= n
	return r.left >= 0
}

func (r *dictReader) private(size, off, countSize int) (cffPrivate, error) {
	key := [2]int{size, off}
	if p, ok := r.seen[key]; ok {
		return p, nil
	}
	if size > 0 && !r.take(size) {
		return cffPrivate{}, invalid("CFF", "Private DICTs overlap too much")
	}
	p, err := parsePrivate(r.data, size, off, countSize)
	if err == nil {
		r.seen[key] = p
	}
	return p, err
}

type cffTop struct {
	charStrings, fdArray, fdSelect int
	vstore                         int
	privSize, privOff              int
	cid                            bool
}

func readTopDict(b []byte) (cffTop, error) {
	t := cffTop{charStrings: -1, fdArray: -1, fdSelect: -1, vstore: -1, privSize: -1}
	err := walkDict(b, func(op int, a []float64) {
		last := func() int {
			if len(a) == 0 || a[len(a)-1] < 0 || a[len(a)-1] > 1<<30 {
				return -1
			}
			return int(a[len(a)-1])
		}
		switch op {
		case dictCharStrings:
			t.charStrings = last()
		case dictFDArray:
			t.fdArray = last()
		case dictFDSelect:
			t.fdSelect = last()
		case dictVStore:
			t.vstore = last()
		case dictROS:
			t.cid = true
		case dictPrivate:
			if len(a) >= 2 && a[0] >= 0 && a[0] <= 1<<30 && a[1] >= 0 && a[1] <= 1<<30 {
				t.privSize, t.privOff = int(a[0]), int(a[1])
			}
		}
	})
	return t, err
}

// loadCFF parses the table's INDEXes and DICTs once per Face.
func (f *Face) loadCFF() (*cffFont, error) {
	f.cffOnce.Do(func() {
		if f.format == OutlineCFF2 {
			f.cff, f.cffErr = parseCFF2(f.cff2Data)
		} else {
			f.cff, f.cffErr = parseCFF(f.cffData)
		}
	})
	return f.cff, f.cffErr
}

func parseCFF(d []byte) (*cffFont, error) {
	if len(d) < 4 || u8(d, 0) != 1 {
		return nil, invalid("CFF", "header missing or major version is not 1")
	}
	hdr := u8(d, 2)
	_, pos, err := parseIndex(d, hdr) // Name INDEX
	if err != nil {
		return nil, err
	}
	topIx, pos, err := parseIndex(d, pos)
	if err != nil {
		return nil, err
	}
	_, pos, err = parseIndex(d, pos) // String INDEX
	if err != nil {
		return nil, err
	}
	c := &cffFont{data: d}
	if c.gsubrs, _, err = parseIndex(d, pos); err != nil {
		return nil, err
	}
	topData, ok := topIx.get(0)
	if !ok {
		return nil, invalid("CFF", "Top DICT missing")
	}
	top, err := readTopDict(topData)
	if err != nil {
		return nil, err
	}
	if top.charStrings < 0 {
		return nil, invalid("CFF", "Top DICT has no CharStrings")
	}
	if c.charstrings, _, err = parseIndex(d, top.charStrings); err != nil {
		return nil, err
	}
	if top.cid && top.fdArray >= 0 {
		fdIx, _, err := parseIndex(d, top.fdArray)
		if err != nil {
			return nil, err
		}
		dicts := newDictReader(d)
		for i := range fdIx.count {
			fd, ok := fdIx.get(i)
			if !ok || !dicts.take(len(fd)) {
				return nil, invalid("CFF", "Font DICT outside the FDArray")
			}
			ft, err := readTopDict(fd)
			if err != nil {
				return nil, err
			}
			var p cffPrivate
			if ft.privSize >= 0 {
				if p, err = dicts.private(ft.privSize, ft.privOff, 2); err != nil {
					return nil, err
				}
			}
			c.privs = append(c.privs, p)
			if len(c.privs) > 256 {
				return nil, invalid("CFF", "more than 256 Font DICTs")
			}
		}
		if top.fdSelect < 0 || top.fdSelect >= len(d) {
			return nil, invalid("CFF", "CID-keyed font without FDSelect")
		}
		c.fdSelect = d[top.fdSelect:]
	} else {
		var p cffPrivate
		if top.privSize >= 0 {
			if p, err = parsePrivate(d, top.privSize, top.privOff, 2); err != nil {
				return nil, err
			}
		}
		c.privs = []cffPrivate{p}
	}
	return c, nil
}

// fdFor returns the Font DICT index of a glyph (TN #5176, "FDSelect").
func (c *cffFont) fdFor(gid int) (int, bool) {
	if c.fdSelect == nil {
		return 0, true
	}
	s := c.fdSelect
	switch u8(s, 0) {
	case 0:
		if gid+1 < len(s) {
			return int(s[1+gid]), true
		}
	case 3:
		n := u16(s, 1)
		if !have(s, 3, 3*n+2) {
			return 0, false
		}
		// Ranges are (first glyph u16, fd u8); the last range ends at the sentinel.
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			if u16(s, 3+3*m) <= gid {
				lo = m + 1
			} else {
				hi = m
			}
		}
		if lo > 0 && gid < u16(s, 3+3*n) {
			return u8(s, 3+3*(lo-1)+2), true
		}
	case 4: // CFF2: 32-bit range count, first glyph and 16-bit fd per range
		n := u32(s, 1)
		if !have(s, 5, 6*n+4) {
			return 0, false
		}
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			if u32(s, 5+6*m) <= gid {
				lo = m + 1
			} else {
				hi = m
			}
		}
		if lo > 0 && gid < u32(s, 5+6*n) {
			return u16(s, 5+6*(lo-1)+4), true
		}
	}
	return 0, false
}

func (f *Face) outlineCFF(g GlyphID, sink PathSink, coords []int16) (work int, err error) {
	c, err := f.loadCFF()
	if err != nil {
		return 0, err
	}
	code, ok := c.charstrings.get(int(g))
	if !ok {
		return 0, invalid("CFF", "glyph has no charstring")
	}
	fd, ok := c.fdFor(int(g))
	if !ok || fd >= len(c.privs) {
		return 0, invalid("CFF", "glyph's FDSelect entry outside the FDArray")
	}
	s := f.getScratch()
	defer f.putScratch(s)
	cs := &s.cs
	if err := cs.reset(c, &c.privs[fd], sink, coords); err != nil {
		return 0, err
	}
	err = cs.run(code)
	return cs.steps, err
}

// parseCFF2 reads a CFF2 table's header, Top DICT, global subroutines,
// CharStrings, FDArray, FDSelect and variation store (CFF2 "Organization of
// a CFF2 font file").
func parseCFF2(d []byte) (*cffFont, error) {
	if len(d) < 5 || u8(d, 0) != 2 {
		return nil, invalid("CFF2", "header missing or major version is not 2")
	}
	hdr, topLen := u8(d, 2), u16(d, 3)
	if hdr < 5 || !have(d, hdr, topLen) {
		return nil, invalid("CFF2", "Top DICT outside the table")
	}
	top, err := readTopDict(d[hdr : hdr+topLen])
	if err != nil {
		return nil, err
	}
	c := &cffFont{data: d, cff2: true}
	if c.gsubrs, _, err = parseIndexN(d, hdr+topLen, 4); err != nil {
		return nil, err
	}
	if top.charStrings < 0 {
		return nil, invalid("CFF2", "Top DICT has no CharStrings")
	}
	if c.charstrings, _, err = parseIndexN(d, top.charStrings, 4); err != nil {
		return nil, err
	}
	if top.vstore >= 0 {
		if !have(d, top.vstore, 2) || !have(d, top.vstore+2, u16(d, top.vstore)) {
			return nil, invalid("CFF2", "variation store outside the table")
		}
		if c.store, err = varstore.Parse(d[top.vstore+2 : top.vstore+2+u16(d, top.vstore)]); err != nil {
			return nil, invalid("CFF2", "damaged variation store")
		}
	}
	if top.fdArray < 0 {
		c.privs = []cffPrivate{{}}
		return c, nil
	}
	fdIx, _, err := parseIndexN(d, top.fdArray, 4)
	if err != nil {
		return nil, err
	}
	if fdIx.count > 256 {
		return nil, invalid("CFF2", "more than 256 Font DICTs")
	}
	dicts := newDictReader(d)
	for i := range fdIx.count {
		fd, ok := fdIx.get(i)
		if !ok || !dicts.take(len(fd)) {
			return nil, invalid("CFF2", "Font DICT outside the FDArray")
		}
		ft, err := readTopDict(fd)
		if err != nil {
			return nil, err
		}
		var p cffPrivate
		if ft.privSize >= 0 {
			if p, err = dicts.private(ft.privSize, ft.privOff, 4); err != nil {
				return nil, err
			}
		}
		c.privs = append(c.privs, p)
	}
	if len(c.privs) == 0 {
		c.privs = []cffPrivate{{}}
	}
	if top.fdSelect >= 0 {
		if top.fdSelect >= len(d) {
			return nil, invalid("CFF2", "FDSelect outside the table")
		}
		c.fdSelect = d[top.fdSelect:]
	}
	return c, nil
}
