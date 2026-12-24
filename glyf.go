package onefont

import "math"

// Limits for composite glyphs. Components nest by glyph reference, so a font
// can build an exponential tree or a cycle from a few bytes.
const (
	maxCompositeDepth = 32
	maxComponents     = 4096
	maxGlyfPoints     = 1 << 18
)

// glyfFrame is one glyph on the explicit composite stack.
type glyfFrame struct {
	gid    int
	data   []byte
	pos    int  // offset of the next component record
	more   bool // the last component read had MORE_COMPONENTS
	done   bool // simple or empty glyph, or all components read
	basePt int  // index of this glyph's first point in the shared arrays
	ci     int  // index of the next component, for gvar's per-component deltas
	dOff   int  // start of this composite's deltas in the scratch's comp slice

	// The component being built in the child frame above this one.
	flags          int
	a, b, c, d     float32
	dx, dy         float32
	matchP, matchC int
}

// Composite glyph flags (OpenType glyf, "Composite glyph description").
const (
	compArgsAreWords   = 0x0001
	compArgsAreXY      = 0x0002
	compHaveScale      = 0x0008
	compMoreComponents = 0x0020
	compHaveXYScale    = 0x0040
	compHave2x2        = 0x0080
	compScaledOffset   = 0x0800
)

// varCtx carries a TrueType instance's gvar table and coordinates down the
// composite stack; nil means the default design.
type varCtx struct {
	gv     *gvarTable
	coords []int16
}

// glyphData returns the glyf bytes of a glyph through loca; empty for a glyph
// with no outline.
func (f *Face) glyphData(gid int) ([]byte, error) {
	var start, end int
	if f.locaLong {
		if !have(f.loca, 4*gid, 8) {
			return nil, invalid("loca", "too short for the glyph count")
		}
		start, end = u32(f.loca, 4*gid), u32(f.loca, 4*gid+4)
	} else {
		if !have(f.loca, 2*gid, 4) {
			return nil, invalid("loca", "too short for the glyph count")
		}
		start, end = 2*u16(f.loca, 2*gid), 2*u16(f.loca, 2*gid+2)
	}
	if start == end {
		return nil, nil
	}
	if end < start || end > len(f.glyf) {
		return nil, invalid("loca", "glyph offsets reverse or leave glyf")
	}
	return f.glyf[start:end:end], nil
}

func (f *Face) outlineGlyf(g GlyphID, sink PathSink, vc *varCtx) (work int, err error) {
	s := f.getScratch()
	defer f.putScratch(s)
	s.xs, s.ys, s.fl, s.ends, s.stack, s.comp = s.xs[:0], s.ys[:0], s.fl[:0], s.ends[:0], s.stack[:0], s.comp[:0]
	s.work, s.read = 0, 0
	if err := f.loadGlyf(s, int(g), vc); err != nil {
		return s.work + s.read, err
	}
	start := 0
	for _, e := range s.ends {
		emitContour(sink, s.xs[start:e+1], s.ys[start:e+1], s.fl[start:e+1])
		start = e + 1
	}
	return s.work + s.read, nil
}

// loadGlyf collects the points and contour ends of glyph gid, with composites
// resolved, using an explicit stack so nesting never recurses.
func (f *Face) loadGlyf(s *outlineScratch, gid int, vc *varCtx) error {
	if err := f.pushGlyph(s, gid, vc); err != nil {
		return err
	}
	components := 0
	for len(s.stack) > 0 {
		top := len(s.stack) - 1
		fr := &s.stack[top]
		if fr.done {
			child := *fr
			s.stack = s.stack[:top]
			if child.dOff <= len(s.comp) {
				s.comp = s.comp[:child.dOff]
			}
			if top > 0 {
				mergeComponent(s, &s.stack[top-1], child.basePt)
				if top == 1 && s.wantRanges {
					s.ranges = append(s.ranges, [2]int{child.basePt, len(s.xs)})
				}
			}
			continue
		}
		if !fr.more {
			fr.done = true
			continue
		}
		// Component record: flags, glyphIndex, two arguments, optional transform.
		d := fr.data
		p := fr.pos
		if !have(d, p, 4) {
			return invalid("glyf", "component record outside the glyph")
		}
		flags, child := u16(d, p), u16(d, p+2)
		p += 4
		var a1, a2 int
		if flags&compArgsAreWords != 0 {
			if !have(d, p, 4) {
				return invalid("glyf", "component arguments outside the glyph")
			}
			if flags&compArgsAreXY != 0 {
				a1, a2 = i16(d, p), i16(d, p+2)
			} else {
				a1, a2 = u16(d, p), u16(d, p+2)
			}
			p += 4
		} else {
			if !have(d, p, 2) {
				return invalid("glyf", "component arguments outside the glyph")
			}
			if flags&compArgsAreXY != 0 {
				a1, a2 = int(int8(d[p])), int(int8(d[p+1]))
			} else {
				a1, a2 = int(d[p]), int(d[p+1])
			}
			p += 2
		}
		fr.a, fr.b, fr.c, fr.d = 1, 0, 0, 1
		f2 := func(off int) float32 { return float32(i16(d, off)) / 16384 }
		switch {
		case flags&compHaveScale != 0:
			if !have(d, p, 2) {
				return invalid("glyf", "component transform outside the glyph")
			}
			fr.a = f2(p)
			fr.d = fr.a
			p += 2
		case flags&compHaveXYScale != 0:
			if !have(d, p, 4) {
				return invalid("glyf", "component transform outside the glyph")
			}
			fr.a, fr.d = f2(p), f2(p+2)
			p += 4
		case flags&compHave2x2 != 0:
			if !have(d, p, 8) {
				return invalid("glyf", "component transform outside the glyph")
			}
			// Stored as xscale, scale01, scale10, yscale: x' = xscale*x + scale10*y.
			fr.a, fr.b, fr.c, fr.d = f2(p), f2(p+2), f2(p+4), f2(p+6)
			p += 8
		}
		fr.pos, fr.more, fr.flags = p, flags&compMoreComponents != 0, flags
		fr.dx, fr.dy, fr.matchP, fr.matchC = float32(a1), float32(a2), a1, a2
		if vc != nil && flags&compArgsAreXY != 0 && fr.dOff+2*fr.ci+1 < len(s.comp) {
			// gvar moves a component by treating its offset as a point.
			fr.dx += s.comp[fr.dOff+2*fr.ci]
			fr.dy += s.comp[fr.dOff+2*fr.ci+1]
		}
		fr.ci++
		components++
		if components > maxComponents {
			return invalid("glyf", "too many components in one glyph")
		}
		if err := f.pushGlyph(s, child, vc); err != nil {
			return err
		}
	}
	return nil
}

// mergeComponent places a finished child's points (from index cb) into its
// parent using the component record the parent holds.
func mergeComponent(s *outlineScratch, parent *glyfFrame, cb int) {
	a, b, c, d := parent.a, parent.b, parent.c, parent.d
	if a != 1 || b != 0 || c != 0 || d != 1 {
		for i := cb; i < len(s.xs); i++ {
			x, y := s.xs[i], s.ys[i]
			s.xs[i], s.ys[i] = a*x+c*y, b*x+d*y
		}
	}
	dx, dy := parent.dx, parent.dy
	if parent.flags&compArgsAreXY == 0 {
		// Point matching: align the child's point with a point already placed
		// in the parent. An index outside either glyph leaves the offset 0.
		dx, dy = 0, 0
		pi, ci := parent.basePt+parent.matchP, cb+parent.matchC
		if pi < cb && ci < len(s.xs) {
			dx, dy = s.xs[pi]-s.xs[ci], s.ys[pi]-s.ys[ci]
		}
	} else if parent.flags&compScaledOffset != 0 {
		dx, dy = dx*a+dy*c, dx*b+dy*d
	}
	if dx != 0 || dy != 0 {
		for i := cb; i < len(s.xs); i++ {
			s.xs[i] += dx
			s.ys[i] += dy
		}
	}
}

// pushGlyph pushes glyph gid's frame, reading a simple glyph's points at once.
func (f *Face) pushGlyph(s *outlineScratch, gid int, vc *varCtx) error {
	if len(s.stack) >= maxCompositeDepth {
		return invalid("glyf", "composite glyphs nest too deeply")
	}
	for i := range s.stack {
		if s.stack[i].gid == gid {
			return invalid("glyf", "composite glyph contains itself")
		}
	}
	if gid >= f.numGlyphs {
		return invalid("glyf", "component glyph id out of range")
	}
	data, err := f.glyphData(gid)
	if err != nil {
		return err
	}
	fr := glyfFrame{gid: gid, data: data, basePt: len(s.xs), done: true, dOff: len(s.comp)}
	if len(data) > 0 {
		if len(data) < 10 {
			return invalid("glyf", "glyph header outside the glyph")
		}
		switch nc := i16(data, 0); {
		case nc >= 0:
			endBase := len(s.ends)
			if err := readSimple(s, data, nc); err != nil {
				return err
			}
			if vc != nil {
				n := len(s.xs) - fr.basePt
				if err := vc.gv.glyphDeltas(s, gid, n+4, vc.coords, s.ends[endBase:], fr.basePt); err != nil {
					return err
				}
				for i := range n {
					s.xs[fr.basePt+i] += s.dx[i]
					s.ys[fr.basePt+i] += s.dy[i]
				}
			}
		case nc == -1:
			fr.done, fr.more, fr.pos = false, true, 10
			s.read++
			if vc != nil {
				n, err := countComponents(data)
				if err != nil {
					return err
				}
				if err := vc.gv.glyphDeltas(s, gid, n+4, vc.coords, nil, 0); err != nil {
					return err
				}
				for i := range n {
					s.comp = append(s.comp, s.dx[i], s.dy[i])
				}
			}
		default:
			return invalid("glyf", "numberOfContours below -1")
		}
	}
	s.stack = append(s.stack, fr)
	return nil
}

// readSimple appends a simple glyph's points and contour ends (OpenType glyf,
// "Simple glyph description"). Contour ends are absolute point indices.
func readSimple(s *outlineScratch, d []byte, nc int) error {
	if !have(d, 10, 2*nc+2) {
		return invalid("glyf", "contour end points outside the glyph")
	}
	base := len(s.xs)
	prev := -1
	for i := range nc {
		e := u16(d, 10+2*i)
		if e <= prev {
			return invalid("glyf", "contour end points not increasing")
		}
		prev = e
	}
	n := prev + 1
	if base+n > maxGlyfPoints {
		return invalid("glyf", "too many points")
	}
	// Counted before decoding: a glyph that turns out truncated has been read
	// this far.
	s.read += n
	pos := 12 + 2*nc + u16(d, 10+2*nc) // skip the hinting instructions
	end := base + n
	for len(s.fl) < end {
		if pos >= len(d) {
			return invalid("glyf", "flags outside the glyph")
		}
		fl := d[pos]
		pos++
		s.fl = append(s.fl, fl)
		if fl&8 != 0 { // repeat count follows
			if pos >= len(d) {
				return invalid("glyf", "flags outside the glyph")
			}
			for r := int(d[pos]); r > 0 && len(s.fl) < end; r-- {
				s.fl = append(s.fl, fl)
			}
			pos++
		}
	}
	for pass := range 2 {
		short, same := uint8(2), uint8(0x10)
		out := &s.xs
		if pass == 1 {
			short, same, out = 4, 0x20, &s.ys
		}
		v := 0
		for i := base; i < end; i++ {
			fl := s.fl[i]
			switch {
			case fl&short != 0:
				if pos >= len(d) {
					return invalid("glyf", "coordinates outside the glyph")
				}
				if fl&same != 0 {
					v += int(d[pos])
				} else {
					v -= int(d[pos])
				}
				pos++
			case fl&same == 0:
				if !have(d, pos, 2) {
					return invalid("glyf", "coordinates outside the glyph")
				}
				v += i16(d, pos)
				pos += 2
			}
			*out = append(*out, float32(v))
		}
	}
	for i := range nc {
		s.ends = append(s.ends, base+u16(d, 10+2*i))
	}
	return nil
}

// emitContour draws one TrueType contour. Two consecutive off-curve points
// imply an on-curve point at their midpoint (glyf, "Simple glyph
// description"); a contour may start on an off-curve point.
func emitContour(sink PathSink, xs, ys []float32, fl []uint8) {
	n := len(xs)
	if n == 0 {
		return
	}
	var sx, sy float32
	first, count := 0, n
	switch {
	case fl[0]&1 != 0:
		sx, sy, first, count = xs[0], ys[0], 1, n-1
	case fl[n-1]&1 != 0:
		sx, sy, count = xs[n-1], ys[n-1], n-1
	default:
		sx, sy = (xs[0]+xs[n-1])/2, (ys[0]+ys[n-1])/2
	}
	sink.MoveTo(sx, sy)
	var cx, cy float32
	pending := false
	for i := first; i < first+count; i++ {
		x, y := xs[i], ys[i]
		switch {
		case fl[i]&1 != 0 && pending:
			sink.QuadTo(cx, cy, x, y)
			pending = false
		case fl[i]&1 != 0:
			sink.LineTo(x, y)
		case pending:
			sink.QuadTo(cx, cy, (cx+x)/2, (cy+y)/2)
			cx, cy = x, y
		default:
			cx, cy, pending = x, y, true
		}
	}
	if pending {
		sink.QuadTo(cx, cy, sx, sy)
	}
	sink.Close()
}

// ContourPoint returns the position of point n of glyph g's outline, in font
// units, counting the points of a composite glyph after its components are
// placed. GPOS anchors of format 2 name glyph points this way. ok is false
// for a face without TrueType outlines, an invalid glyph, or a point the
// glyph does not have.
func (f *Face) ContourPoint(g GlyphID, n int) (x, y int32, ok bool) {
	return f.contourPoint(g, n, nil)
}

// ContourPoint is Face.ContourPoint at the instance, so a variable glyph's
// points have moved with the design.
func (in *Instance) ContourPoint(g GlyphID, n int) (x, y int32, ok bool) {
	if !in.active {
		return in.face.contourPoint(g, n, nil)
	}
	return in.face.contourPoint(g, n, in)
}

func (f *Face) contourPoint(g GlyphID, n int, in *Instance) (x, y int32, ok bool) {
	if f.format != OutlineTrueType || int(g) >= f.numGlyphs || n < 0 {
		return 0, 0, false
	}
	var vc *varCtx
	if in != nil && in.vt.gvar != nil {
		vc = &varCtx{in.vt.gvar, in.coords}
	}
	s := f.getScratch()
	defer f.putScratch(s)
	s.xs, s.ys, s.fl, s.ends, s.stack, s.comp = s.xs[:0], s.ys[:0], s.fl[:0], s.ends[:0], s.stack[:0], s.comp[:0]
	s.work = 0
	if err := f.loadGlyf(s, int(g), vc); err != nil || n >= len(s.xs) {
		return 0, 0, false
	}
	return int32(math.Floor(float64(s.xs[n]) + 0.5)), int32(math.Floor(float64(s.ys[n]) + 0.5)), true
}
