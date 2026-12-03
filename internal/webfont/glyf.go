package webfont

import "encoding/binary"

// stream is one of the glyf transform's substreams. A read past its end sets
// bad, which the caller checks once per glyph.
type stream struct {
	b   []byte
	pos int
	bad bool
}

func (s *stream) u8() int {
	if s.pos >= len(s.b) {
		s.bad = true
		return 0
	}
	v := s.b[s.pos]
	s.pos++
	return int(v)
}

func (s *stream) u16() int {
	hi := s.u8()
	return hi<<8 | s.u8()
}

func (s *stream) i16() int { return int(int16(s.u16())) }

func (s *stream) bytes(n int) []byte {
	if n < 0 || n > len(s.b)-s.pos {
		s.bad = true
		s.pos = len(s.b)
		return nil
	}
	v := s.b[s.pos : s.pos+n]
	s.pos += n
	return v
}

func (s *stream) u255() int {
	switch c := s.u8(); c {
	case 253:
		return s.u16()
	case 255:
		return 253 + s.u8()
	case 254:
		return 506 + s.u8()
	default:
		return c
	}
}

type glyfResult struct {
	glyf, loca  []byte
	numGlyphs   int
	indexFormat int
	xMin        []int16
}

// Composite glyph component flags (OpenType glyf).
const (
	cArgsAreWords  = 0x0001
	cHaveScale     = 0x0008
	cMore          = 0x0020
	cHaveXYScale   = 0x0040
	cHave2x2       = 0x0080
	cHaveInstr     = 0x0100
	maxGlyphPoints = 1 << 16
)

// reconstructGlyf reverses the glyf transform (WOFF2 section 5.1), producing
// the glyf and loca tables. budget is the number of output bytes still
// allowed; it is checked as the table grows.
func reconstructGlyf(t []byte, budget *int) (*glyfResult, error) {
	if len(t) < 36 {
		return nil, invalid("transformed glyf header outside the table")
	}
	optionFlags := be16(t, 2)
	n := be16(t, 4)
	format := be16(t, 6)
	if format > 1 {
		return nil, invalid("glyf index format")
	}
	var size [7]int
	total := 36
	for i := range size {
		size[i] = int(be32(t, 8+4*i))
		if size[i] < 0 || size[i] > len(t) {
			return nil, invalid("glyf stream size")
		}
		total += size[i]
		if total > len(t) {
			return nil, invalid("glyf streams run past the table")
		}
	}
	take := func(k int) *stream {
		pos := total - sumFrom(size[:], k)
		return &stream{b: t[pos : pos+size[k]]}
	}
	nContour, nPoints, flagS, glyphS, compS, bboxS, instrS := take(0), take(1), take(2), take(3), take(4), take(5), take(6)
	var overlap []byte
	if optionFlags&1 != 0 {
		need := (n + 7) / 8
		if len(t)-total < need {
			return nil, invalid("glyf overlap bitmap outside the table")
		}
		overlap = t[total : total+need]
	}
	bitmapLen := 4 * ((n + 31) / 32)
	if size[5] < bitmapLen || size[0] < 2*n {
		return nil, invalid("glyf streams too short for the glyph count")
	}
	bitmap := bboxS.bytes(bitmapLen)

	res := &glyfResult{numGlyphs: n, indexFormat: format, xMin: make([]int16, n)}
	offsets := make([]int, 0, n+1)
	var glyf []byte
	var xs, ys []int
	var flags []byte
	for g := 0; g < n; g++ {
		offsets = append(offsets, len(glyf))
		nc := int(int16(nContour.u16()))
		explicit := bitmap[g>>3]&(0x80>>(g&7)) != 0
		start := len(glyf)
		switch {
		case nc == 0:
			if explicit {
				return nil, invalid("empty glyph with an explicit bounding box")
			}
		case nc > 0:
			// Contour end points.
			ends := make([]int, nc)
			npts := 0
			for i := range ends {
				c := nPoints.u255()
				npts += c
				if c == 0 || npts > maxGlyphPoints {
					return nil, invalid("glyph contour with no points, or too many points")
				}
				ends[i] = npts - 1
			}
			if nPoints.bad {
				return nil, invalid("point counts outside their stream")
			}
			fl := flagS.bytes(npts)
			if flagS.bad {
				return nil, invalid("flags outside their stream")
			}
			xs, ys, flags = xs[:0], ys[:0], flags[:0]
			x, y := 0, 0
			for _, f := range fl {
				dx, dy, ok := glyphS.triplet(int(f & 0x7F))
				if !ok {
					return nil, invalid("coordinates outside the glyph stream")
				}
				x, y = x+dx, y+dy
				if x != int(int16(x)) || y != int(int16(y)) {
					return nil, invalid("glyph coordinate out of range")
				}
				xs, ys = append(xs, x), append(ys, y)
				on := byte(0)
				if f&0x80 == 0 {
					on = 1
				}
				flags = append(flags, on)
			}
			ilen := glyphS.u255()
			instr := instrS.bytes(ilen)
			if glyphS.bad || instrS.bad {
				return nil, invalid("instructions outside their stream")
			}
			var box [4]int
			if explicit {
				for i := range box {
					box[i] = bboxS.i16()
				}
			} else {
				box = [4]int{xs[0], ys[0], xs[0], ys[0]}
				for i := range xs {
					box[0], box[1] = min(box[0], xs[i]), min(box[1], ys[i])
					box[2], box[3] = max(box[2], xs[i]), max(box[3], ys[i])
				}
			}
			if bboxS.bad {
				return nil, invalid("bounding box outside its stream")
			}
			glyf = binary.BigEndian.AppendUint16(glyf, uint16(nc))
			for _, v := range box {
				glyf = binary.BigEndian.AppendUint16(glyf, uint16(v))
			}
			for _, e := range ends {
				glyf = binary.BigEndian.AppendUint16(glyf, uint16(e))
			}
			glyf = binary.BigEndian.AppendUint16(glyf, uint16(ilen))
			glyf = append(glyf, instr...)
			glyf = appendPoints(glyf, flags, xs, ys, len(overlap) > g/8 && overlap[g>>3]&(0x80>>(g&7)) != 0)
			res.xMin[g] = int16(box[0])
		default:
			if nc != -1 {
				return nil, invalid("bad number of contours")
			}
			if !explicit {
				return nil, invalid("composite glyph without a bounding box")
			}
			var box [4]int
			for i := range box {
				box[i] = bboxS.i16()
			}
			glyf = binary.BigEndian.AppendUint16(glyf, 0xFFFF)
			for _, v := range box {
				glyf = binary.BigEndian.AppendUint16(glyf, uint16(v))
			}
			haveInstr := false
			for more := true; more; {
				fl := compS.u16()
				rec := make([]byte, 0, 16)
				rec = binary.BigEndian.AppendUint16(rec, uint16(fl))
				rec = append(rec, compS.bytes(2)...) // glyph index
				argc := 2
				if fl&cArgsAreWords != 0 {
					argc = 4
				}
				switch {
				case fl&cHaveScale != 0:
					argc += 2
				case fl&cHaveXYScale != 0:
					argc += 4
				case fl&cHave2x2 != 0:
					argc += 8
				}
				rec = append(rec, compS.bytes(argc)...)
				if compS.bad {
					return nil, invalid("composite glyph outside its stream")
				}
				glyf = append(glyf, rec...)
				haveInstr = haveInstr || fl&cHaveInstr != 0
				more = fl&cMore != 0
			}
			if haveInstr {
				ilen := glyphS.u255()
				instr := instrS.bytes(ilen)
				if glyphS.bad || instrS.bad {
					return nil, invalid("composite instructions outside their stream")
				}
				glyf = binary.BigEndian.AppendUint16(glyf, uint16(ilen))
				glyf = append(glyf, instr...)
			}
			if bboxS.bad {
				return nil, invalid("bounding box outside its stream")
			}
			res.xMin[g] = int16(box[0])
		}
		if len(glyf) > start {
			for len(glyf)%4 != 0 {
				glyf = append(glyf, 0)
			}
		}
		if len(glyf) > *budget {
			return nil, ErrTooLarge
		}
	}
	offsets = append(offsets, len(glyf))
	if len(glyf) > *budget-(n+1)*4 {
		return nil, ErrTooLarge
	}
	loca := make([]byte, 0, (n+1)*(2+2*format))
	for _, o := range offsets {
		if format == 0 {
			if o/2 > 0xFFFF {
				return nil, invalid("glyf too large for short loca offsets")
			}
			loca = binary.BigEndian.AppendUint16(loca, uint16(o/2))
		} else {
			loca = binary.BigEndian.AppendUint32(loca, uint32(o))
		}
	}
	*budget -= len(glyf) + len(loca)
	res.glyf, res.loca = glyf, loca
	return res, nil
}

func sumFrom(size []int, k int) int {
	s := 0
	for _, v := range size[k:] {
		s += v
	}
	return s
}

// appendPoints writes the flags and coordinates of a simple glyph in the
// glyf table's own form. flags holds the on-curve bit of each point.
func appendPoints(dst []byte, flags []byte, xs, ys []int, overlap bool) []byte {
	var fl, xb, yb []byte
	px, py := 0, 0
	for i := range xs {
		f := flags[i]
		if i == 0 && overlap {
			f |= 0x40
		}
		dx, dy := xs[i]-px, ys[i]-py
		px, py = xs[i], ys[i]
		switch {
		case dx == 0:
			f |= 0x10
		case dx > -256 && dx < 256:
			f |= 0x02
			if dx > 0 {
				f |= 0x10
				xb = append(xb, byte(dx))
			} else {
				xb = append(xb, byte(-dx))
			}
		default:
			xb = binary.BigEndian.AppendUint16(xb, uint16(int16(dx)))
		}
		switch {
		case dy == 0:
			f |= 0x20
		case dy > -256 && dy < 256:
			f |= 0x04
			if dy > 0 {
				f |= 0x20
				yb = append(yb, byte(dy))
			} else {
				yb = append(yb, byte(-dy))
			}
		default:
			yb = binary.BigEndian.AppendUint16(yb, uint16(int16(dy)))
		}
		fl = append(fl, f)
	}
	dst = append(dst, fl...)
	dst = append(dst, xb...)
	return append(dst, yb...)
}

// triplet decodes the coordinate bytes of one point from its flag's low seven
// bits (WOFF2 section 5.2, "Triplet Encoding").
func (s *stream) triplet(idx int) (dx, dy int, ok bool) {
	neg := func(v int, positive bool) int {
		if positive {
			return v
		}
		return -v
	}
	switch {
	case idx < 10:
		dy = neg((idx>>1)*256+s.u8(), idx&1 != 0)
	case idx < 20:
		i := idx - 10
		dx = neg((i>>1)*256+s.u8(), i&1 != 0)
	case idx < 84:
		i := idx - 20
		b := s.u8()
		dx = neg(1+(i/16)*16+b>>4, i&1 != 0)
		dy = neg(1+((i>>2)&3)*16+b&15, i&2 != 0)
	case idx < 120:
		i := idx - 84
		b0, b1 := s.u8(), s.u8()
		dx = neg(1+(i/12)*256+b0, i&1 != 0)
		dy = neg(1+((i%12)>>2)*256+b1, i&2 != 0)
	case idx < 124:
		i := idx - 120
		b0, b1, b2 := s.u8(), s.u8(), s.u8()
		dx = neg(b0<<4|b1>>4, i&1 != 0)
		dy = neg((b1&15)<<8|b2, i&2 != 0)
	default:
		i := idx - 124
		b0, b1, b2, b3 := s.u8(), s.u8(), s.u8(), s.u8()
		dx = neg(b0<<8|b1, i&1 != 0)
		dy = neg(b2<<8|b3, i&2 != 0)
	}
	return dx, dy, !s.bad
}

// reconstructHmtx reverses the hmtx transform (WOFF2 section 5.4): the left
// side bearings the flags leave out are the glyphs' xMin values.
func reconstructHmtx(t, hhea []byte, xMin []int16) ([]byte, error) {
	n := len(xMin)
	if len(hhea) < 36 {
		return nil, invalid("transformed hmtx needs an hhea table")
	}
	numH := be16(hhea, 34)
	if numH == 0 || numH > n || len(t) < 1 {
		return nil, invalid("hmtx metric count")
	}
	flags := t[0]
	if flags&^3 != 0 || flags&3 == 0 {
		return nil, invalid("hmtx transform flags")
	}
	s := &stream{b: t, pos: 1}
	adv := make([]int, numH)
	for i := range adv {
		adv[i] = s.u16()
	}
	lsb := make([]int, n)
	for i := 0; i < n; i++ {
		switch {
		case i < numH && flags&1 != 0, i >= numH && flags&2 != 0:
			lsb[i] = int(xMin[i])
		}
	}
	if flags&1 == 0 {
		for i := 0; i < numH; i++ {
			lsb[i] = s.i16()
		}
	}
	if flags&2 == 0 {
		for i := numH; i < n; i++ {
			lsb[i] = s.i16()
		}
	}
	if s.bad || s.pos != len(t) {
		return nil, invalid("hmtx data does not match the glyph count")
	}
	out := make([]byte, 0, 4*numH+2*(n-numH))
	for i := 0; i < n; i++ {
		if i < numH {
			out = binary.BigEndian.AppendUint16(out, uint16(adv[i]))
		}
		out = binary.BigEndian.AppendUint16(out, uint16(lsb[i]))
	}
	return out, nil
}
