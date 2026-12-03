// Package brotli decodes the Brotli compressed data format (RFC 7932).
//
// It is written for untrusted input: every read is bounds-checked, the output
// never exceeds the limit the caller gives, and a damaged stream gives an
// error, never a panic. It is a decoder only.
package brotli

import (
	_ "embed" // the static dictionary
	"errors"
	"math/bits"
)

// Errors a stream can cause.
var (
	// ErrCorrupt reports a stream the format does not allow, or one that ends
	// early.
	ErrCorrupt = errors.New("brotli: corrupt stream")
	// ErrTooLarge reports a stream that decompresses to more than the limit.
	ErrTooLarge = errors.New("brotli: decompressed data exceeds the limit")
)

//go:embed dictionary.bin
var dictionary []byte

const (
	numTransforms = 121
	maxWordLength = 24
	minWordLength = 4
)

// ndbits is the bit depth of the word index for each word length
// (RFC 7932 appendix A).
var ndbits = [25]uint8{0, 0, 0, 0, 10, 10, 11, 11, 10, 10, 10, 10, 10, 9, 9, 8, 7, 7, 8, 7, 7, 6, 6, 5, 5}

// dictOffset is the offset in dictionary of the first word of each length.
var dictOffset = func() (o [26]int) {
	for l := 0; l < 25; l++ {
		n := 0
		if l >= minWordLength {
			n = 1 << ndbits[l]
		}
		o[l+1] = o[l] + l*n
	}
	return
}()

type transformKind uint8

const (
	kIdentity transformKind = iota
	kFermentFirst
	kFermentAll
	kOmitFirst1
	kOmitFirst2
	kOmitFirst3
	kOmitFirst4
	kOmitFirst5
	kOmitFirst6
	kOmitFirst7
	kOmitFirst8
	kOmitFirst9
	kOmitLast1
	kOmitLast2
	kOmitLast3
	kOmitLast4
	kOmitLast5
	kOmitLast6
	kOmitLast7
	kOmitLast8
	kOmitLast9
)

type transform struct {
	prefix string
	kind   transformKind
	suffix string
}

// Tables of the length codes (RFC 7932 section 5) and block counts
// (section 6): the smallest value and the number of extra bits of each code.
var (
	insertBase  = [24]uint32{0, 1, 2, 3, 4, 5, 6, 8, 10, 14, 18, 26, 34, 50, 66, 98, 130, 194, 322, 578, 1090, 2114, 6210, 22594}
	insertExtra = [24]uint8{0, 0, 0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 7, 8, 9, 10, 12, 14, 24}
	copyBase    = [24]uint32{2, 3, 4, 5, 6, 7, 8, 9, 10, 12, 14, 18, 22, 30, 38, 54, 70, 102, 134, 198, 326, 582, 1094, 2118}
	copyExtra   = [24]uint8{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 7, 8, 9, 10, 24}
	blockBase   = [26]uint32{1, 5, 9, 13, 17, 25, 33, 41, 49, 65, 81, 97, 113, 145, 177, 209, 241, 305, 369, 497, 753, 1265, 2289, 4337, 8433, 16625}
	blockExtra  = [26]uint8{2, 2, 2, 2, 3, 3, 3, 3, 4, 4, 4, 4, 5, 5, 5, 5, 6, 6, 6, 7, 8, 9, 10, 11, 12, 13}
	// The insert-and-copy code is split in 64-code cells; each cell fixes the
	// first insert length code and the first copy length code of its eight by
	// eight block.
	cellInsert = [11]uint8{0, 0, 0, 0, 8, 8, 0, 16, 8, 16, 16}
	cellCopy   = [11]uint8{0, 8, 0, 8, 0, 8, 16, 0, 16, 8, 16}
)

func init() {
	// The block count table's last code has 24 extra bits.
	blockExtra[25] = 24
}

// Decode decompresses the Brotli stream src. The result is at most maxOut
// bytes; a stream that would produce more gives [ErrTooLarge]. Bytes after
// the end of the stream are ignored.
func Decode(src []byte, maxOut int) ([]byte, error) {
	d := decoder{r: bitReader{src: src}, maxOut: maxOut}
	if err := d.run(); err != nil {
		return nil, err
	}
	return d.out, nil
}

// ---- bit reader ----

// bitReader reads bits least significant first. Reading past the end sets
// over, which callers check at points that bound their loops.
type bitReader struct {
	src  []byte
	pos  int
	bits uint64
	n    uint
	over bool
}

func (r *bitReader) fill() {
	for r.n <= 56 && r.pos < len(r.src) {
		r.bits |= uint64(r.src[r.pos]) << r.n
		r.pos++
		r.n += 8
	}
}

// read returns the next k bits (k <= 32) as an integer.
func (r *bitReader) read(k uint) uint32 {
	if k == 0 {
		return 0
	}
	r.fill()
	if k > r.n {
		r.over = true
		r.n, r.bits = 0, 0
		return 0
	}
	v := uint32(r.bits & (1<<k - 1))
	r.bits >>= k
	r.n -= k
	return v
}

// peek returns the next k bits without taking them; bits past the end are 0.
func (r *bitReader) peek(k uint) uint32 {
	r.fill()
	return uint32(r.bits & (1<<k - 1))
}

func (r *bitReader) drop(k uint) {
	if k > r.n {
		r.over = true
		r.n, r.bits = 0, 0
		return
	}
	r.bits >>= k
	r.n -= k
}

// alignByte drops the bits up to the next byte boundary and reports whether
// they were all zero.
func (r *bitReader) alignByte() bool {
	k := r.n % 8
	v := r.bits & (1<<k - 1)
	r.bits >>= k
	r.n -= k
	return v == 0
}

// readBytes returns the next n whole bytes; the reader must be byte aligned.
func (r *bitReader) readBytes(dst []byte, n int) []byte {
	for n > 0 && r.n >= 8 {
		dst = append(dst, byte(r.bits))
		r.bits >>= 8
		r.n -= 8
		n--
	}
	if n > len(r.src)-r.pos {
		r.over = true
		return dst
	}
	dst = append(dst, r.src[r.pos:r.pos+n]...)
	r.pos += n
	return dst
}

// ---- prefix codes ----

const (
	maxCodeLen = 15
	fastBits   = 8
)

// huffman is a canonical prefix code. Codes up to fastBits long decode with
// one table lookup; longer ones walk the canonical code lengths.
type huffman struct {
	fast   [1 << fastBits]uint16 // length<<10 | symbol, or 0 for a longer code
	count  [maxCodeLen + 1]uint16
	syms   []uint16 // symbols in order of code length, then value
	single bool     // one symbol, no bits
	sym    uint16
}

// build makes the code from the code lengths of the symbols 0..len(lengths)-1.
// The lengths must fill the code space exactly, which the callers check.
func (h *huffman) build(lengths []uint8) {
	*h = huffman{}
	var next [maxCodeLen + 2]uint16
	for _, l := range lengths {
		if l != 0 {
			h.count[l]++
		}
	}
	n := 0
	var offs [maxCodeLen + 2]int
	for l := 1; l <= maxCodeLen; l++ {
		offs[l] = n
		n += int(h.count[l])
	}
	h.syms = make([]uint16, n)
	for s, l := range lengths {
		if l != 0 {
			h.syms[offs[l]] = uint16(s)
			offs[l]++
		}
	}
	// Fill the fast table. Codes are read most significant bit first from a
	// least significant first stream, so the table is indexed by the reversed
	// code.
	code := uint32(0)
	idx := 0
	for l := 1; l <= maxCodeLen; l++ {
		next[l] = uint16(code)
		for i := 0; i < int(h.count[l]); i++ {
			if l <= fastBits {
				rev := bits.Reverse32(code) >> (32 - uint(l))
				e := uint16(l)<<10 | h.syms[idx]
				for k := rev; k < 1<<fastBits; k += 1 << uint(l) {
					h.fast[k] = e
				}
			}
			code++
			idx++
		}
		code <<= 1
	}
}

// buildSingle makes the code of one symbol, which takes no bits.
func (h *huffman) buildSingle(sym int) {
	*h = huffman{single: true, sym: uint16(sym)}
}

// decode reads one symbol.
func (r *bitReader) decode(h *huffman) int {
	if h.single {
		return int(h.sym)
	}
	v := r.peek(maxCodeLen)
	if e := h.fast[v&(1<<fastBits-1)]; e != 0 {
		r.drop(uint(e >> 10))
		return int(e & 1023)
	}
	// Walk the canonical code: first is the first code of the length and
	// index the position of its first symbol.
	code, first, index := 0, 0, 0
	for l := 1; l <= maxCodeLen; l++ {
		code |= int(v>>uint(l-1)) & 1
		c := int(h.count[l])
		if code-first < c {
			r.drop(uint(l))
			return int(h.syms[index+code-first])
		}
		index += c
		first = (first + c) << 1
		code <<= 1
	}
	r.over = true
	return 0
}

// codeLengthOrder is the order the code length code's own lengths come in.
var codeLengthOrder = [18]uint8{1, 2, 3, 4, 0, 5, 17, 6, 16, 7, 8, 9, 10, 11, 12, 13, 14, 15}

// readCodeLengthLength reads one length of the code length code with its
// variable-length code (RFC 7932 section 3.5).
func (r *bitReader) readCodeLengthLength() uint8 {
	v := r.peek(4)
	switch v & 3 {
	case 0:
		r.drop(2)
		return 0
	case 2:
		r.drop(2)
		return 3
	case 1:
		r.drop(2)
		return 4
	}
	if v&4 == 0 {
		r.drop(3)
		return 2
	}
	r.drop(4)
	if v&8 == 0 {
		return 1
	}
	return 5
}

// readPrefixCode reads a prefix code over an alphabet of the given size.
func (r *bitReader) readPrefixCode(h *huffman, alphabet int) error {
	hskip := r.read(2)
	if r.over {
		return ErrCorrupt
	}
	var lengths [704 + 16 + 256]uint8 // the largest alphabet, with room to spare
	if alphabet > len(lengths) {
		return ErrCorrupt
	}
	ls := lengths[:alphabet]
	if hskip == 1 {
		return r.readSimpleCode(h, ls)
	}
	var cl [18]uint8
	space := 32
	numCodes := 0
	for i := int(hskip); i < 18; i++ {
		l := r.readCodeLengthLength()
		cl[codeLengthOrder[i]] = l
		if l != 0 {
			space -= 32 >> l
			numCodes++
			if space <= 0 {
				break
			}
		}
	}
	if r.over || !(numCodes == 1 || space == 0) {
		return ErrCorrupt
	}
	var clh huffman
	if numCodes == 1 {
		for s, l := range cl {
			if l != 0 {
				clh.buildSingle(s)
			}
		}
	} else {
		clh.build(cl[:])
	}
	sym, prev := 0, uint8(8)
	repeat, repeatLen := 0, uint8(0)
	space = 32768
	for sym < alphabet && space > 0 {
		c := r.decode(&clh)
		if r.over {
			return ErrCorrupt
		}
		if c < 16 {
			repeat = 0
			ls[sym] = uint8(c)
			sym++
			if c != 0 {
				prev = uint8(c)
				space -= 32768 >> uint(c)
			}
			continue
		}
		extra := uint(2)
		newLen := prev
		if c == 17 {
			extra, newLen = 3, 0
		}
		if repeatLen != newLen {
			repeat, repeatLen = 0, newLen
		}
		old := repeat
		if repeat > 0 {
			repeat = (repeat - 2) << extra
		}
		repeat += int(r.read(extra)) + 3
		delta := repeat - old
		if sym+delta > alphabet {
			return ErrCorrupt
		}
		for i := 0; i < delta; i++ {
			ls[sym+i] = repeatLen
		}
		sym += delta
		if repeatLen != 0 {
			space -= delta << (15 - uint(repeatLen))
		}
	}
	if r.over || space != 0 {
		return ErrCorrupt
	}
	h.build(ls)
	return nil
}

// readSimpleCode reads a prefix code of up to four symbols (section 3.4).
func (r *bitReader) readSimpleCode(h *huffman, ls []uint8) error {
	n := int(r.read(2)) + 1
	symBits := uint(bits.Len(uint(len(ls) - 1)))
	var syms [4]int
	for i := range n {
		s := int(r.read(symBits))
		if s >= len(ls) {
			return ErrCorrupt
		}
		for _, p := range syms[:i] {
			if p == s {
				return ErrCorrupt
			}
		}
		syms[i] = s
	}
	if r.over {
		return ErrCorrupt
	}
	switch n {
	case 1:
		h.buildSingle(syms[0])
		return nil
	case 2:
		ls[syms[0]], ls[syms[1]] = 1, 1
	case 3:
		ls[syms[0]], ls[syms[1]], ls[syms[2]] = 1, 2, 2
	case 4:
		if r.read(1) == 0 {
			for _, s := range syms {
				ls[s] = 2
			}
		} else {
			ls[syms[0]], ls[syms[1]], ls[syms[2]], ls[syms[3]] = 1, 2, 3, 3
		}
	}
	if r.over {
		return ErrCorrupt
	}
	h.build(ls)
	return nil
}

// readVarLen reads a count of 1 to 256 in the variable-length form of the
// meta-block header.
func (r *bitReader) readVarLen() int {
	if r.read(1) == 0 {
		return 1
	}
	n := uint(r.read(3))
	if n == 0 {
		return 2
	}
	return 1<<n + 1 + int(r.read(n))
}

// ---- decoder ----

// blockSwitch is the state of one block category: literals, insert-and-copy
// lengths or distances.
type blockSwitch struct {
	n         int // number of block types
	typeCode  huffman
	countCode huffman
	count     int // commands or symbols left in the current block
	cur, prev int
}

// readHeader reads the number of block types and, when there are several,
// their prefix codes and the first block count.
func (b *blockSwitch) readHeader(r *bitReader) error {
	b.n = r.readVarLen()
	b.cur, b.prev = 0, 1
	b.count = 1 << 24
	if b.n >= 2 {
		if err := r.readPrefixCode(&b.typeCode, b.n+2); err != nil {
			return err
		}
		if err := r.readPrefixCode(&b.countCode, 26); err != nil {
			return err
		}
		b.count = b.readCount(r)
	}
	if r.over {
		return ErrCorrupt
	}
	return nil
}

func (b *blockSwitch) readCount(r *bitReader) int {
	s := r.decode(&b.countCode)
	return int(blockBase[s]) + int(r.read(uint(blockExtra[s])))
}

// next starts a new block of this category.
func (b *blockSwitch) next(r *bitReader) {
	s := r.decode(&b.typeCode)
	var t int
	switch s {
	case 0:
		t = b.prev
	case 1:
		t = b.cur + 1
		if t >= b.n {
			t = 0
		}
	default:
		t = s - 2
	}
	b.prev, b.cur = b.cur, t
	b.count = b.readCount(r)
}

type decoder struct {
	r      bitReader
	out    []byte
	maxOut int
	window int    // maximum backward distance
	rb     [4]int // the four last distances (section 4)
	rbN    int    // pushes so far: the last distance is rb[(rbN-1)&3]

	scratch [maxWordLength + 13 + 1]byte
}

func (d *decoder) run() error {
	r := &d.r
	switch {
	case r.read(1) == 0:
		d.window = 1<<16 - 16
	default:
		n := r.read(3)
		if n != 0 {
			d.window = 1<<(17+n) - 16
		} else if m := r.read(3); m == 0 {
			d.window = 1<<17 - 16
		} else if m == 1 {
			return ErrCorrupt
		} else {
			d.window = 1<<(8+m) - 16
		}
	}
	d.rb, d.rbN = [4]int{16, 15, 11, 4}, 4
	for {
		last, err := d.metaBlock()
		if err != nil {
			return err
		}
		if last {
			return nil
		}
	}
}

// metaBlock decodes one meta-block and reports whether it was the last.
func (d *decoder) metaBlock() (last bool, err error) {
	r := &d.r
	isLast := r.read(1) == 1
	if isLast && r.read(1) == 1 { // ISLASTEMPTY
		return true, d.check()
	}
	nibbles := r.read(2)
	if nibbles == 3 { // metadata block: no uncompressed data
		if r.read(1) != 0 {
			return false, ErrCorrupt
		}
		nb := int(r.read(2))
		skip := 0
		for i := 0; i < nb; i++ {
			b := int(r.read(8))
			skip |= b << (8 * i)
			if i == nb-1 && nb > 1 && b == 0 {
				return false, ErrCorrupt
			}
		}
		if nb > 0 {
			skip++
		}
		if !r.alignByte() {
			return false, ErrCorrupt
		}
		var sink []byte
		for skip > 0 {
			k := min(skip, 4096)
			sink = r.readBytes(sink[:0], k)
			if r.over {
				return false, ErrCorrupt
			}
			skip -= k
		}
		return isLast, d.check()
	}
	nn := uint(nibbles) + 4
	mlen := 0
	for i := uint(0); i < nn; i++ {
		v := int(r.read(4))
		mlen |= v << (4 * i)
		if i == nn-1 && nn > 4 && v == 0 {
			return false, ErrCorrupt
		}
	}
	mlen++
	if r.over {
		return false, ErrCorrupt
	}
	if len(d.out)+mlen > d.maxOut {
		return false, ErrTooLarge
	}
	if !isLast && r.read(1) == 1 { // ISUNCOMPRESSED
		if !r.alignByte() {
			return false, ErrCorrupt
		}
		d.out = r.readBytes(d.out, mlen)
		return false, d.check()
	}
	if err := d.compressed(mlen); err != nil {
		return false, err
	}
	return isLast, d.check()
}

func (d *decoder) check() error {
	if d.r.over {
		return ErrCorrupt
	}
	return nil
}

// compressed decodes the commands of a compressed meta-block of mlen bytes.
func (d *decoder) compressed(mlen int) error {
	r := &d.r
	var bl [3]blockSwitch // literals, insert-and-copy, distances
	for i := range bl {
		if err := bl[i].readHeader(r); err != nil {
			return err
		}
	}
	npostfix := uint(r.read(2))
	ndirect := int(r.read(4)) << npostfix
	modes := make([]uint8, bl[0].n)
	for i := range modes {
		modes[i] = uint8(r.read(2))
	}
	ntreesL := r.readVarLen()
	cmapL, err := r.readContextMap(64*bl[0].n, ntreesL)
	if err != nil {
		return err
	}
	ntreesD := r.readVarLen()
	cmapD, err := r.readContextMap(4*bl[2].n, ntreesD)
	if err != nil {
		return err
	}
	litTrees := make([]huffman, ntreesL)
	for i := range litTrees {
		if err := r.readPrefixCode(&litTrees[i], 256); err != nil {
			return err
		}
	}
	icTrees := make([]huffman, bl[1].n)
	for i := range icTrees {
		if err := r.readPrefixCode(&icTrees[i], 704); err != nil {
			return err
		}
	}
	distAlphabet := 16 + ndirect + 48<<npostfix
	distTrees := make([]huffman, ntreesD)
	for i := range distTrees {
		if err := r.readPrefixCode(&distTrees[i], distAlphabet); err != nil {
			return err
		}
	}

	end := len(d.out) + mlen
	for len(d.out) < end {
		if r.over {
			return ErrCorrupt
		}
		if bl[1].count == 0 {
			bl[1].next(r)
		}
		bl[1].count--
		code := r.decode(&icTrees[bl[1].cur])
		cell := code >> 6
		insCode := int(cellInsert[cell]) + (code>>3)&7
		cpyCode := int(cellCopy[cell]) + code&7
		insLen := int(insertBase[insCode]) + int(r.read(uint(insertExtra[insCode])))
		cpyLen := int(copyBase[cpyCode]) + int(r.read(uint(copyExtra[cpyCode])))
		if r.over || insLen > end-len(d.out) {
			return ErrCorrupt
		}
		for ; insLen > 0; insLen-- {
			if bl[0].count == 0 {
				bl[0].next(r)
			}
			bl[0].count--
			var p1, p2 byte
			if n := len(d.out); n > 0 {
				p1 = d.out[n-1]
				if n > 1 {
					p2 = d.out[n-2]
				}
			}
			var cid int
			switch modes[bl[0].cur] {
			case 0:
				cid = int(p1 & 0x3f)
			case 1:
				cid = int(p1 >> 2)
			case 2:
				cid = int(lut0[p1] | lut1[p2])
			default:
				cid = int(lut2[p1]<<3 | lut2[p2])
			}
			d.out = append(d.out, byte(r.decode(&litTrees[cmapL[64*bl[0].cur+cid]])))
			if r.over {
				return ErrCorrupt
			}
		}
		if len(d.out) == end {
			break // the last command's copy length is ignored
		}
		var distance int
		push := false
		if code < 128 {
			distance = d.rb[(d.rbN-1)&3]
		} else {
			if bl[2].count == 0 {
				bl[2].next(r)
			}
			bl[2].count--
			cctx := min(cpyLen, 5) - 2
			dsym := r.decode(&distTrees[cmapD[4*bl[2].cur+cctx]])
			if r.over {
				return ErrCorrupt
			}
			distance, push = d.distance(dsym, ndirect, npostfix)
			if distance <= 0 {
				return ErrCorrupt
			}
		}
		maxDist := min(d.window, len(d.out))
		if distance <= maxDist {
			if cpyLen > end-len(d.out) {
				return ErrCorrupt
			}
			if push {
				d.rb[d.rbN&3] = distance
				d.rbN++
			}
			start := len(d.out) - distance
			for i := 0; i < cpyLen; i++ {
				d.out = append(d.out, d.out[start+i])
			}
			continue
		}
		// A distance past the window is a word of the static dictionary.
		if cpyLen < minWordLength || cpyLen > maxWordLength {
			return ErrCorrupt
		}
		wordID := distance - (maxDist + 1)
		idx := wordID & (1<<ndbits[cpyLen] - 1)
		tid := wordID >> ndbits[cpyLen]
		if tid >= numTransforms {
			return ErrCorrupt
		}
		off := dictOffset[cpyLen] + idx*cpyLen
		word := d.transformWord(dictionary[off:off+cpyLen], &transforms[tid])
		if len(word) > end-len(d.out) {
			return ErrCorrupt
		}
		d.out = append(d.out, word...)
	}
	return nil
}

// shortDist gives, for the distance symbols 0 to 15, which of the last
// distances they start from (0 is the last) and what they add to it.
var (
	shortDistBase  = [16]uint8{0, 1, 2, 3, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1}
	shortDistDelta = [16]int8{0, 0, 0, 0, -1, 1, -2, 2, -3, 3, -1, 1, -2, 2, -3, 3}
)

// distance turns a distance symbol, with the extra bits that follow it, into
// a backward distance (section 4). push says whether it enters the ring of
// last distances, if it is not a dictionary reference.
func (d *decoder) distance(dsym, ndirect int, npostfix uint) (dist int, push bool) {
	switch {
	case dsym < 16:
		last := d.rb[(d.rbN-1-int(shortDistBase[dsym]))&3]
		return last + int(shortDistDelta[dsym]), dsym != 0
	case dsym < 16+ndirect:
		return dsym - 15, true
	}
	x := dsym - ndirect - 16
	nbits := uint(1 + x>>(npostfix+1))
	hcode := x >> npostfix
	lcode := x & (1<<npostfix - 1)
	offset := (2+hcode&1)<<nbits - 4
	extra := int(d.r.read(nbits))
	return (offset+extra)<<npostfix + lcode + ndirect + 1, true
}

// transformWord applies a word transformation (section 8) to a dictionary
// word. The result is valid until the next call.
func (d *decoder) transformWord(w []byte, t *transform) []byte {
	b := append(d.scratch[:0], t.prefix...)
	k := int(t.kind)
	switch {
	case t.kind == kIdentity:
		b = append(b, w...)
	case t.kind == kFermentFirst || t.kind == kFermentAll:
		start := len(b)
		b = append(b, w...)
		if len(w) > 0 {
			if t.kind == kFermentFirst {
				ferment(b[start:], 0)
			} else {
				for i := 0; i < len(w); {
					i += ferment(b[start:], i)
				}
			}
		}
	case t.kind <= kOmitFirst9:
		if n := k - int(kOmitFirst1) + 1; len(w) > n {
			b = append(b, w[n:]...)
		}
	default:
		if n := k - int(kOmitLast1) + 1; len(w) > n {
			b = append(b, w[:len(w)-n]...)
		}
	}
	return append(b, t.suffix...)
}

// ferment changes the case of the UTF-8 character at pos the way the
// FermentFirst and FermentAll transforms do, and returns its length.
func ferment(w []byte, pos int) int {
	switch c := w[pos]; {
	case c < 192:
		if c >= 'a' && c <= 'z' {
			w[pos] ^= 32
		}
		return 1
	case c < 224:
		if pos+1 < len(w) {
			w[pos+1] ^= 32
		}
		return 2
	default:
		if pos+2 < len(w) {
			w[pos+2] ^= 5
		}
		return 3
	}
}

// readContextMap reads a context map of the given size over ntrees prefix
// codes (section 7.3).
func (r *bitReader) readContextMap(size, ntrees int) ([]uint8, error) {
	m := make([]uint8, size)
	if ntrees < 2 {
		return m, nil
	}
	maxRun := 0
	if r.read(1) == 1 {
		maxRun = int(r.read(4)) + 1
	}
	var h huffman
	if err := r.readPrefixCode(&h, ntrees+maxRun); err != nil {
		return nil, err
	}
	for i := 0; i < size; {
		s := r.decode(&h)
		if r.over {
			return nil, ErrCorrupt
		}
		switch {
		case s == 0:
			i++
		case s <= maxRun:
			run := 1<<uint(s) + int(r.read(uint(s)))
			if i+run > size {
				return nil, ErrCorrupt
			}
			i += run
		default:
			m[i] = uint8(s - maxRun)
			i++
		}
	}
	if r.read(1) == 1 { // inverse move-to-front
		var mtf [256]uint8
		for i := range mtf {
			mtf[i] = uint8(i)
		}
		for i, idx := range m {
			v := mtf[idx]
			m[i] = v
			copy(mtf[1:idx+1], mtf[:idx])
			mtf[0] = v
		}
	}
	if r.over {
		return nil, ErrCorrupt
	}
	return m, nil
}
