package onefont

import "iter"

// PathSink receives an outline as a sequence of contours in font units, y up.
// Every contour is MoveTo, any number of segments, then Close. TrueType
// outlines produce only QuadTo curves and CFF outlines only CubicTo; neither
// is converted to the other.
type PathSink interface {
	MoveTo(x, y float32)
	LineTo(x, y float32)
	// QuadTo draws a quadratic curve with control point (cx, cy) to (x, y).
	QuadTo(cx, cy, x, y float32)
	// CubicTo draws a cubic curve with control points (c1x, c1y) and (c2x, c2y) to (x, y).
	CubicTo(c1x, c1y, c2x, c2y, x, y float32)
	// Close ends the contour with a line back to its start.
	Close()
}

// Point is a position in font units.
type Point struct{ X, Y float32 }

// PathSegmentKind says what a PathSegment draws.
type PathSegmentKind uint8

// The kinds of PathSegment.
const (
	PathMove PathSegmentKind = iota
	PathLine
	PathQuad
	PathCubic
	PathClose
)

// String names the kind: "move", "line", "quad", "cubic" or "close".
func (k PathSegmentKind) String() string {
	switch k {
	case PathMove:
		return "move"
	case PathLine:
		return "line"
	case PathQuad:
		return "quad"
	case PathCubic:
		return "cubic"
	}
	return "close"
}

// PathSegment is one path command. Pts holds the points the kind uses, in
// drawing order: PathMove and PathLine use Pts[0]; PathQuad uses control,
// end; PathCubic uses control 1, control 2, end; PathClose uses none.
type PathSegment struct {
	Kind PathSegmentKind
	Pts  [3]Point
}

// Path records an outline. The zero value is an empty path ready to use, and
// *Path implements PathSink. Segments is exported so a caller can read it
// directly or append segments of its own, as long as every contour starts
// with PathMove; Reset keeps the backing array for reuse.
type Path struct {
	Segments []PathSegment
}

// Reset empties the path, keeping its capacity.
func (p *Path) Reset() { p.Segments = p.Segments[:0] }

// MoveTo implements PathSink.
func (p *Path) MoveTo(x, y float32) {
	p.Segments = append(p.Segments, PathSegment{Kind: PathMove, Pts: [3]Point{{x, y}}})
}

// LineTo implements PathSink.
func (p *Path) LineTo(x, y float32) {
	p.Segments = append(p.Segments, PathSegment{Kind: PathLine, Pts: [3]Point{{x, y}}})
}

// QuadTo implements PathSink.
func (p *Path) QuadTo(cx, cy, x, y float32) {
	p.Segments = append(p.Segments, PathSegment{Kind: PathQuad, Pts: [3]Point{{cx, cy}, {x, y}}})
}

// CubicTo implements PathSink.
func (p *Path) CubicTo(c1x, c1y, c2x, c2y, x, y float32) {
	p.Segments = append(p.Segments, PathSegment{Kind: PathCubic, Pts: [3]Point{{c1x, c1y}, {c2x, c2y}, {x, y}}})
}

// Close implements PathSink.
func (p *Path) Close() { p.Segments = append(p.Segments, PathSegment{Kind: PathClose}) }

// All iterates over the path's segments in order.
func (p *Path) All() iter.Seq[PathSegment] {
	return func(yield func(PathSegment) bool) {
		for _, s := range p.Segments {
			if !yield(s) {
				return
			}
		}
	}
}

// Outline draws glyph g into sink in font units. A glyph without an outline
// (a space) draws nothing and returns nil. TrueType composite glyphs are
// resolved with their transforms applied. On error the sink may already hold
// part of the glyph; draw into a Path and discard it.
//
// Errors wrap ErrGlyphID (g is not below NumGlyphs), ErrInvalidFont (damaged
// glyph data, or a limit exceeded: composite depth 32, 4096 components, a
// charstring of more than 256 thousand operators or deeper than 16
// subroutines). A face with no outline table at all (colour bitmap and SVG
// fonts; see [Face.HasOutlines]) gives every glyph an empty outline.
func (f *Face) Outline(g GlyphID, sink PathSink) error {
	_, err := f.outline(g, sink, nil)
	return err
}

// outline draws glyph g at an instance, or at the default design when in is
// nil. work is what running the glyph's program cost: charstring operators, or
// points moved by gvar tuples.
func (f *Face) outline(g GlyphID, sink PathSink, in *Instance) (work int, err error) {
	if int(g) >= f.numGlyphs {
		return 0, &FontError{Err: ErrGlyphID, Detail: "glyph id is not below maxp.numGlyphs"}
	}
	var coords []int16
	if in != nil {
		coords = in.coords
	}
	switch f.format {
	case OutlineTrueType:
		var vc *varCtx
		if in != nil && in.vt.gvar != nil {
			vc = &varCtx{in.vt.gvar, coords}
		}
		return f.outlineGlyf(g, sink, vc)
	case OutlineCFF, OutlineCFF2:
		return f.outlineCFF(g, sink, coords)
	}
	// No outline table: colour fonts made of bitmaps, SVG documents or paint
	// graphs. Every glyph is empty; the colour data is read through
	// Colors, BitmapAt and SVGDocument.
	return 0, nil
}

// GlyphPath returns glyph g's outline as a Path.
func (f *Face) GlyphPath(g GlyphID) (Path, error) {
	var p Path
	err := f.Outline(g, &p)
	return p, err
}

// outlineScratch is the working memory of one Outline call, pooled per Face
// so a warmed-up call allocates nothing.
type outlineScratch struct {
	work int // gvar points processed for the outline being loaded
	// read counts what else loading it went through: glyph points and
	// components, tuple headers, shared point numbers and cleared deltas.
	// Shaping charges it to the face with work.
	read int

	xs, ys []float32
	fl     []uint8 // glyf point flags; bit 0 is on-curve
	ends   []int
	stack  []glyfFrame
	cs     charstring

	// gvar working memory: point deltas of the glyph being drawn, one tuple's
	// decoded deltas, and the per-tuple state of untouched-point inference.
	dx, dy, tdx, tdy, fx, fy []float32
	touched                  []bool
	ptsShared, ptsPriv       []int32
	comp                     []float32 // component offset deltas of the open composites, x then y per component

	// With wantRanges, loadGlyf records the first point and the end of each
	// direct component of the glyph it loads, for GlyphDescription.
	ranges     [][2]int
	wantRanges bool
}

func (f *Face) getScratch() *outlineScratch {
	if s, ok := f.scratch.Get().(*outlineScratch); ok {
		return s
	}
	return new(outlineScratch)
}

func (f *Face) putScratch(s *outlineScratch) { f.scratch.Put(s) }
