package onefont

import "math"

// Rect is an axis-aligned box in font units. The zero Rect is the box of
// an empty outline.
type Rect struct {
	MinX, MinY, MaxX, MaxY float32
}

// Empty reports whether the box has no area.
func (r Rect) Empty() bool { return r.MaxX <= r.MinX || r.MaxY <= r.MinY }

// Affine is a two-dimensional affine map. It takes the point (x, y) to
// (A*x + C*y + E, B*x + D*y + F), the column-vector form: A and D scale, B
// and C shear or rotate, E and F translate. The zero Affine collapses every
// point to the origin; [IdentityAffine] leaves points where they are.
type Affine struct {
	A, B, C, D, E, F float32
}

// IdentityAffine returns the Affine that moves nothing.
func IdentityAffine() Affine { return Affine{A: 1, D: 1} }

// Scale returns the Affine that multiplies x by sx and y by sy. Outlines are
// y up; the y-flip a y-down canvas needs, at scale s, is Scale(s, -s).
func Scale(sx, sy float32) Affine { return Affine{A: sx, D: sy} }

// Translate returns the Affine that moves every point by (x, y).
func Translate(x, y float32) Affine { return Affine{A: 1, D: 1, E: x, F: y} }

// Mul returns the composition of m and n: the Affine that applies n first and
// then m, so m.Mul(n).Apply(x, y) equals m.Apply(n.Apply(x, y)). Scaling a
// path by s and then moving it by (dx, dy) is Translate(dx, dy).Mul(Scale(s, s)).
func (m Affine) Mul(n Affine) Affine {
	return Affine{
		A: m.A*n.A + m.C*n.B, B: m.B*n.A + m.D*n.B,
		C: m.A*n.C + m.C*n.D, D: m.B*n.C + m.D*n.D,
		E: m.A*n.E + m.C*n.F + m.E, F: m.B*n.E + m.D*n.F + m.F,
	}
}

// Apply returns the image of the point (x, y).
func (m Affine) Apply(x, y float32) (float32, float32) {
	return m.A*x + m.C*y + m.E, m.B*x + m.D*y + m.F
}

// Transform maps every point of the path through m, in place. Control
// points move with the end points, so curves stay the same kind: a map with
// a negative determinant mirrors the outline and reverses its winding, and
// the segments keep their order.
func (p *Path) Transform(m Affine) {
	for i := range p.Segments {
		s := &p.Segments[i]
		n := 0
		switch s.Kind {
		case PathMove, PathLine:
			n = 1
		case PathQuad:
			n = 2
		case PathCubic:
			n = 3
		}
		for j := range n {
			s.Pts[j].X, s.Pts[j].Y = m.Apply(s.Pts[j].X, s.Pts[j].Y)
		}
	}
}

// Bounds returns two boxes of the outline: tight, which fits the curves
// themselves (a curve that bulges past its end points is measured at its
// extremum, and a control point outside the curve does not widen it), and
// control, which fits every point including off-curve control points. A
// path with no points gives two zero boxes.
func (p *Path) Bounds() (tight, control Rect) {
	var b boundsSink
	for _, s := range p.Segments {
		switch s.Kind {
		case PathMove:
			b.MoveTo(s.Pts[0].X, s.Pts[0].Y)
		case PathLine:
			b.LineTo(s.Pts[0].X, s.Pts[0].Y)
		case PathQuad:
			b.QuadTo(s.Pts[0].X, s.Pts[0].Y, s.Pts[1].X, s.Pts[1].Y)
		case PathCubic:
			b.CubicTo(s.Pts[0].X, s.Pts[0].Y, s.Pts[1].X, s.Pts[1].Y, s.Pts[2].X, s.Pts[2].Y)
		case PathClose:
			b.Close()
		}
	}
	return b.tb.rect(), b.cb.rect()
}

// boundsSink measures an outline as it is drawn, keeping none of it.
type boundsSink struct {
	tb, cb     boxAcc
	cur, start Point
}

func (b *boundsSink) MoveTo(x, y float32) {
	b.start = Point{x, y}
	b.LineTo(x, y)
}

func (b *boundsSink) LineTo(x, y float32) {
	b.cur = Point{x, y}
	b.tb.add(x, y)
	b.cb.add(x, y)
}

func (b *boundsSink) QuadTo(cx, cy, x, y float32) {
	cur, c, e := b.cur, Point{cx, cy}, Point{x, y}
	b.cb.add(c.X, c.Y)
	b.cb.add(e.X, e.Y)
	b.tb.add(e.X, e.Y)
	if t, ok := quadExtremum(cur.X, c.X, e.X); ok {
		x, y := quadAt(cur, c, e, t)
		b.tb.add(x, y)
	}
	if t, ok := quadExtremum(cur.Y, c.Y, e.Y); ok {
		x, y := quadAt(cur, c, e, t)
		b.tb.add(x, y)
	}
	b.cur = e
}

func (b *boundsSink) CubicTo(c1x, c1y, c2x, c2y, x, y float32) {
	cur, c1, c2, e := b.cur, Point{c1x, c1y}, Point{c2x, c2y}, Point{x, y}
	b.cb.add(c1.X, c1.Y)
	b.cb.add(c2.X, c2.Y)
	b.cb.add(e.X, e.Y)
	b.tb.add(e.X, e.Y)
	ts, nt := cubicExtrema(cur.X, c1.X, c2.X, e.X)
	for _, t := range ts[:nt] {
		x, y := cubicAt(cur, c1, c2, e, t)
		b.tb.add(x, y)
	}
	ts, nt = cubicExtrema(cur.Y, c1.Y, c2.Y, e.Y)
	for _, t := range ts[:nt] {
		x, y := cubicAt(cur, c1, c2, e, t)
		b.tb.add(x, y)
	}
	b.cur = e
}

func (b *boundsSink) Close() { b.cur = b.start }

type boxAcc struct {
	r  Rect
	ok bool
}

func (b *boxAcc) add(x, y float32) {
	if !b.ok {
		b.r, b.ok = Rect{x, y, x, y}, true
		return
	}
	b.r.MinX, b.r.MaxX = min(b.r.MinX, x), max(b.r.MaxX, x)
	b.r.MinY, b.r.MaxY = min(b.r.MinY, y), max(b.r.MaxY, y)
}

func (b *boxAcc) rect() Rect { return b.r }

// quadExtremum returns the parameter in (0, 1) where one coordinate of a
// quadratic Bezier curve with that coordinate's values a, b, c is extreme.
func quadExtremum(a, b, c float32) (float64, bool) {
	d := float64(a) - 2*float64(b) + float64(c)
	if d == 0 {
		return 0, false
	}
	t := (float64(a) - float64(b)) / d
	return t, t > 0 && t < 1
}

func quadAt(p0, p1, p2 Point, t float64) (float32, float32) {
	u := 1 - t
	return float32(u*u*float64(p0.X) + 2*u*t*float64(p1.X) + t*t*float64(p2.X)),
		float32(u*u*float64(p0.Y) + 2*u*t*float64(p1.Y) + t*t*float64(p2.Y))
}

// cubicExtrema returns the parameters in (0, 1) where one coordinate of a
// cubic Bezier curve with values a, b, c, d is extreme: the roots of the
// derivative, a quadratic.
func cubicExtrema(a, b, c, d float32) (out [2]float64, n int) {
	// B'(t)/3 = (c1 - c0) at^2... expanded: A t^2 + 2 B t + C with
	// A = -a + 3b - 3c + d, B = a - 2b + c, C = b - a.
	qa := -float64(a) + 3*float64(b) - 3*float64(c) + float64(d)
	qb := float64(a) - 2*float64(b) + float64(c)
	qc := float64(b) - float64(a)
	add := func(t float64) {
		if t > 0 && t < 1 && !math.IsNaN(t) {
			out[n] = t
			n++
		}
	}
	if math.Abs(qa) < 1e-12 {
		if qb != 0 {
			add(-qc / (2 * qb))
		}
		return out, n
	}
	disc := qb*qb - qa*qc
	if disc < 0 {
		return out, 0
	}
	sq := math.Sqrt(disc)
	add((-qb + sq) / qa)
	add((-qb - sq) / qa)
	return out, n
}

func cubicAt(p0, p1, p2, p3 Point, t float64) (float32, float32) {
	u := 1 - t
	w0, w1, w2, w3 := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
	return float32(w0*float64(p0.X) + w1*float64(p1.X) + w2*float64(p2.X) + w3*float64(p3.X)),
		float32(w0*float64(p0.Y) + w1*float64(p1.Y) + w2*float64(p2.Y) + w3*float64(p3.Y))
}

// GlyphBounds returns the tight and control boxes of glyph g's outline (see
// [Path.Bounds]) in font units. A glyph without an outline has two zero
// boxes. Errors are those of [Face.Outline].
func (f *Face) GlyphBounds(g GlyphID) (tight, control Rect, err error) {
	var b boundsSink
	if err = f.Outline(g, &b); err != nil {
		return Rect{}, Rect{}, err
	}
	return b.tb.rect(), b.cb.rect(), nil
}

// GlyphBounds is [Face.GlyphBounds] at the instance.
func (in *Instance) GlyphBounds(g GlyphID) (tight, control Rect, err error) {
	var b boundsSink
	if err = in.Outline(g, &b); err != nil {
		return Rect{}, Rect{}, err
	}
	return b.tb.rect(), b.cb.rect(), nil
}
