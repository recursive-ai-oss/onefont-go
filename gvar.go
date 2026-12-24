package onefont

import "recursiveai.org/go/onefont/internal/varstore"

// gvar work limits. A glyph's tuple count is at most 4095 by the format, and
// each tuple that applies costs a pass over the glyph's points, so the total
// is capped per glyph.
const (
	maxGvarWork = 1 << 22 // points processed over all tuples of one outline
)

type gvarTable struct {
	axisCount   int
	sharedCount int
	shared      []byte // sharedCount tuples of axisCount F2DOT14 values
	glyphCount  int
	long        bool
	offsets     []byte
	array       []byte // glyphVariationData array, from its offset to the end of the table
}

// parseGvar reads the gvar header (OpenType gvar, "Table format").
func parseGvar(t []byte, axisCount int) (*gvarTable, error) {
	if len(t) < 20 || u16(t, 0) != 1 {
		return nil, invalid("gvar", "header missing or major version is not 1")
	}
	g := &gvarTable{axisCount: u16(t, 4), sharedCount: u16(t, 6), glyphCount: u16(t, 12), long: u16(t, 14)&1 != 0}
	if g.axisCount != axisCount {
		return nil, invalid("gvar", "axis count differs from fvar")
	}
	sharedOff, arrayOff := u32(t, 8), u32(t, 16)
	if !have(t, sharedOff, g.sharedCount*g.axisCount*2) {
		return nil, invalid("gvar", "shared tuples outside the table")
	}
	g.shared = t[sharedOff : sharedOff+g.sharedCount*g.axisCount*2]
	osz := 2
	if g.long {
		osz = 4
	}
	if !have(t, 20, (g.glyphCount+1)*osz) || arrayOff > len(t) {
		return nil, invalid("gvar", "glyph offsets outside the table")
	}
	g.offsets = t[20 : 20+(g.glyphCount+1)*osz]
	g.array = t[arrayOff:]
	return g, nil
}

// glyphData returns glyph gid's GlyphVariationData, empty when the glyph has
// no variations.
func (g *gvarTable) glyphData(gid int) ([]byte, error) {
	if gid >= g.glyphCount {
		return nil, nil
	}
	var a, b int
	if g.long {
		a, b = u32(g.offsets, 4*gid), u32(g.offsets, 4*gid+4)
	} else {
		a, b = 2*u16(g.offsets, 2*gid), 2*u16(g.offsets, 2*gid+2)
	}
	if a == b {
		return nil, nil
	}
	if b < a || b > len(g.array) {
		return nil, invalid("gvar", "glyph variation data outside the table")
	}
	return g.array[a:b], nil
}

// Flags of GlyphVariationData's tupleVariationCount and of a tuple's tupleIndex.
const (
	gvarSharedPoints  = 0x8000
	gvarCountMask     = 0x0FFF
	gvarEmbeddedPeak  = 0x8000
	gvarIntermediate  = 0x4000
	gvarPrivatePoints = 0x2000
	gvarIndexMask     = 0x0FFF
)

// readPoints decodes packed point numbers (gvar, "Packed point numbers") at
// buf[pos:] into dst. all is true when the tuple covers every point. A point
// beyond n-1 or a count above n is invalid.
func readPoints(buf []byte, pos, n int, dst []int32) (pts []int32, all bool, next int, err error) {
	dst = dst[:0]
	if pos >= len(buf) {
		return dst, false, pos, invalid("gvar", "point numbers outside the tuple data")
	}
	c := int(buf[pos])
	pos++
	if c == 0 {
		return dst, true, pos, nil
	}
	if c&0x80 != 0 {
		if pos >= len(buf) {
			return dst, false, pos, invalid("gvar", "point numbers outside the tuple data")
		}
		c = (c&0x7F)<<8 | int(buf[pos])
		pos++
	}
	if c > n {
		return dst, false, pos, invalid("gvar", "more points than the glyph has")
	}
	last := 0
	for len(dst) < c {
		if pos >= len(buf) {
			return dst, false, pos, invalid("gvar", "point numbers outside the tuple data")
		}
		ctl := int(buf[pos])
		pos++
		run := ctl&0x7F + 1
		words := ctl&0x80 != 0
		if len(dst)+run > c {
			return dst, false, pos, invalid("gvar", "point run exceeds the point count")
		}
		for range run {
			if words {
				if !have(buf, pos, 2) {
					return dst, false, pos, invalid("gvar", "point numbers outside the tuple data")
				}
				last += u16(buf, pos)
				pos += 2
			} else {
				if pos >= len(buf) {
					return dst, false, pos, invalid("gvar", "point numbers outside the tuple data")
				}
				last += int(buf[pos])
				pos++
			}
			if last >= n {
				return dst, false, pos, invalid("gvar", "point number past the last point")
			}
			dst = append(dst, int32(last))
		}
	}
	return dst, false, pos, nil
}

// readDeltas decodes count packed deltas (gvar, "Packed deltas") into dst[:count].
func readDeltas(buf []byte, pos, count int, dst []float32) (int, error) {
	for i := 0; i < count; {
		if pos >= len(buf) {
			return pos, invalid("gvar", "deltas outside the tuple data")
		}
		ctl := int(buf[pos])
		pos++
		run := ctl&0x3F + 1
		if i+run > count {
			return pos, invalid("gvar", "delta run exceeds the point count")
		}
		switch {
		case ctl&0x80 != 0:
			for range run {
				dst[i] = 0
				i++
			}
		case ctl&0x40 != 0:
			if !have(buf, pos, 2*run) {
				return pos, invalid("gvar", "deltas outside the tuple data")
			}
			for range run {
				dst[i] = float32(i16(buf, pos))
				pos += 2
				i++
			}
		default:
			if !have(buf, pos, run) {
				return pos, invalid("gvar", "deltas outside the tuple data")
			}
			for range run {
				dst[i] = float32(int8(buf[pos]))
				pos++
				i++
			}
		}
	}
	return pos, nil
}

// tupleScalar is the scalar of one tuple at coords (gvar, "Tuple variation
// store": the product over axes of each axis's contribution).
func tupleScalar(coords []int16, peak, start, end []byte, axisCount int, intermediate bool) float64 {
	s := 1.0
	for a := range axisCount {
		pk := i16(peak, 2*a)
		if pk == 0 {
			continue
		}
		var st, en int
		if intermediate {
			st, en = i16(start, 2*a), i16(end, 2*a)
		} else {
			st, en = min(0, pk), max(0, pk)
		}
		c := 0
		if a < len(coords) {
			c = int(coords[a])
		}
		s *= varstore.AxisScalar(c, st, pk, en)
		if s == 0 {
			return 0
		}
	}
	return s
}

// glyphDeltas computes the variation deltas of glyph gid at coords into
// s.dx, s.dy (length nPts, which counts the glyph's points or components plus
// the four phantom points). ends are the absolute contour end indexes of a
// simple glyph whose first point is base in s.xs, s.ys; they enable
// interpolation of untouched points (gvar, "Inferred deltas for un-referenced
// point numbers"). A composite passes nil ends.
func (g *gvarTable) glyphDeltas(s *outlineScratch, gid, nPts int, coords []int16, ends []int, base int) error {
	s.dx, s.dy = growZero(s.dx, nPts), growZero(s.dy, nPts)
	s.read += nPts
	data, err := g.glyphData(gid)
	if err != nil || len(data) == 0 {
		return err
	}
	if len(data) < 4 {
		return invalid("gvar", "glyph variation data header outside the table")
	}
	count := u16(data, 0) & gvarCountMask
	flags := u16(data, 0)
	dataOff := u16(data, 2)
	if dataOff > len(data) {
		return invalid("gvar", "serialized data offset outside the glyph data")
	}
	ser := data[dataOff:]
	pos := 0
	sharedAll := false
	if flags&gvarSharedPoints != 0 {
		s.ptsShared, sharedAll, pos, err = readPoints(ser, pos, nPts, s.ptsShared)
		s.read += len(s.ptsShared)
		if err != nil {
			return err
		}
	}
	hdr := 4
	ac := g.axisCount
	for range count {
		if !have(data, hdr, 4) {
			return invalid("gvar", "tuple header outside the glyph data")
		}
		size, idx := u16(data, hdr), u16(data, hdr+2)
		hdr += 4
		var peak, start, end []byte
		if idx&gvarEmbeddedPeak != 0 {
			if !have(data, hdr, 2*ac) {
				return invalid("gvar", "tuple peak outside the glyph data")
			}
			peak = data[hdr : hdr+2*ac]
			hdr += 2 * ac
		} else {
			si := idx & gvarIndexMask
			if si >= g.sharedCount {
				return invalid("gvar", "shared tuple index out of range")
			}
			peak = g.shared[si*2*ac : (si+1)*2*ac]
		}
		inter := idx&gvarIntermediate != 0
		if inter {
			if !have(data, hdr, 4*ac) {
				return invalid("gvar", "intermediate region outside the glyph data")
			}
			start, end = data[hdr:hdr+2*ac], data[hdr+2*ac:hdr+4*ac]
			hdr += 4 * ac
		}
		if !have(ser, pos, size) {
			return invalid("gvar", "tuple data outside the glyph data")
		}
		tdata := ser[pos : pos+size]
		pos += size
		s.read += ac // a tuple that does not apply still costs its header
		sc := tupleScalar(coords, peak, start, end, ac, inter)
		if sc == 0 {
			continue
		}
		tp, all := 0, sharedAll
		pts := s.ptsShared
		if idx&gvarPrivatePoints != 0 {
			s.ptsPriv, all, tp, err = readPoints(tdata, 0, nPts, s.ptsPriv)
			if err != nil {
				return err
			}
			pts = s.ptsPriv
		} else if flags&gvarSharedPoints == 0 {
			all = true // no point numbers anywhere: the tuple covers every point
		}
		cnt := len(pts)
		if all {
			cnt = nPts
		}
		// The bound is over the whole outline: a composite glyph can place one
		// heavy glyph thousands of times.
		if s.work += nPts; s.work > maxGvarWork {
			return invalid("gvar", "too much tuple work for one glyph")
		}
		s.tdx, s.tdy = grow(s.tdx, cnt), grow(s.tdy, cnt)
		if tp, err = readDeltas(tdata, tp, cnt, s.tdx); err != nil {
			return err
		}
		if _, err = readDeltas(tdata, tp, cnt, s.tdy); err != nil {
			return err
		}
		fsc := float32(sc)
		if all {
			for i := range nPts {
				s.dx[i] += fsc * s.tdx[i]
				s.dy[i] += fsc * s.tdy[i]
			}
			continue
		}
		s.fx, s.fy = growZero(s.fx, nPts), growZero(s.fy, nPts)
		s.touched = growZeroBool(s.touched, nPts)
		for i, p := range pts {
			s.fx[p], s.fy[p], s.touched[p] = s.tdx[i], s.tdy[i], true
		}
		if ends != nil {
			start := 0
			for _, e := range ends {
				iupContour(s.xs[base:], s.fx, s.touched, start, e-base)
				iupContour(s.ys[base:], s.fy, s.touched, start, e-base)
				start = e - base + 1
			}
		}
		for i := range nPts {
			s.dx[i] += fsc * s.fx[i]
			s.dy[i] += fsc * s.fy[i]
		}
	}
	return nil
}

func grow(b []float32, n int) []float32 {
	if cap(b) < n {
		return make([]float32, n)
	}
	return b[:n]
}

func growZero(b []float32, n int) []float32 {
	b = grow(b, n)
	clear(b)
	return b
}

func growZeroBool(b []bool, n int) []bool {
	if cap(b) < n {
		return make([]bool, n)
	}
	b = b[:n]
	clear(b)
	return b
}

// iupContour infers the deltas d of untouched points start..end (indexes
// into orig, d and touched) from the touched points around them in the same
// contour, along one axis (TrueType's "interpolate untouched points").
func iupContour(orig, d []float32, touched []bool, start, end int) {
	n := end - start + 1
	if n <= 0 || end >= len(orig) || end >= len(touched) {
		return
	}
	first := -1
	for i := range n {
		if touched[start+i] {
			first = i
			break
		}
	}
	if first < 0 {
		return
	}
	prev := first
	for {
		cur := prev + 1
		for cur < n && !touched[start+cur] {
			cur++
		}
		if cur == n {
			cur = first
		}
		m := (cur - prev + n) % n
		if m == 0 {
			m = n
		}
		for k := 1; k < m; k++ {
			j := start + (prev+k)%n
			d[j] = inferDelta(orig[j], orig[start+prev], orig[start+cur], d[start+prev], d[start+cur])
		}
		if cur == first {
			return
		}
		prev = cur
	}
}

// inferDelta gives a point at coordinate o the delta interpolated between
// two touched reference points (coordinates a and b, deltas da and db): a
// point outside their range takes the nearer reference's delta, and equal
// reference coordinates give their delta when it agrees and 0 when not.
func inferDelta(o, a, b, da, db float32) float32 {
	if a == b {
		if da == db {
			return da
		}
		return 0
	}
	if a > b {
		a, b, da, db = b, a, db, da
	}
	switch {
	case o <= a:
		return da
	case o >= b:
		return db
	}
	return da + (o-a)/(b-a)*(db-da)
}

// gvarAdvanceDelta returns the change of glyph gid's advance from gvar's
// phantom points: the horizontal movement of the right phantom point relative
// to the left one (OpenType gvar, "Phantom points").
func (f *Face) gvarAdvanceDelta(gid int, in *Instance) (delta float64, work int) {
	if gid >= f.numGlyphs {
		return 0, 0
	}
	s := f.getScratch()
	defer f.putScratch(s)
	s.work, s.read = 0, 0
	data, err := f.glyphData(gid)
	if err != nil {
		return 0, s.work + s.read
	}
	n := 0
	if len(data) >= 10 {
		switch nc := i16(data, 0); {
		case nc > 0:
			n = u16(data, 10+2*(nc-1)) + 1
		case nc == -1:
			if n, err = countComponents(data); err != nil {
				return 0, s.work + s.read
			}
		}
	}
	if err := in.vt.gvar.glyphDeltas(s, gid, n+4, in.coords, nil, 0); err != nil {
		return 0, s.work + s.read
	}
	return float64(s.dx[n+1]) - float64(s.dx[n]), s.work + s.read
}

// countComponents counts a composite glyph's component records.
func countComponents(d []byte) (int, error) {
	pos, n := 10, 0
	for {
		if !have(d, pos, 4) {
			return 0, invalid("glyf", "component record outside the glyph")
		}
		flags := u16(d, pos)
		pos += 4
		if flags&compArgsAreWords != 0 {
			pos += 4
		} else {
			pos += 2
		}
		switch {
		case flags&compHaveScale != 0:
			pos += 2
		case flags&compHaveXYScale != 0:
			pos += 4
		case flags&compHave2x2 != 0:
			pos += 8
		}
		if n++; n > maxComponents {
			return 0, invalid("glyf", "too many components in one glyph")
		}
		if flags&compMoreComponents == 0 {
			return n, nil
		}
	}
}
