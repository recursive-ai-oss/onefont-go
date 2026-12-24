package onefont

import (
	"fmt"
	"math"

	"recursiveai.org/go/onefont/internal/varstore"
)

// Table tags of the colour glyph formats.
const (
	TagCOLR Tag = 'C'<<24 | 'O'<<16 | 'L'<<8 | 'R'
	TagCPAL Tag = 'C'<<24 | 'P'<<16 | 'A'<<8 | 'L'
	TagSVG  Tag = 'S'<<24 | 'V'<<16 | 'G'<<8 | ' '
	TagSbix Tag = 's'<<24 | 'b'<<16 | 'i'<<8 | 'x'
	TagCBDT Tag = 'C'<<24 | 'B'<<16 | 'D'<<8 | 'T'
	TagCBLC Tag = 'C'<<24 | 'B'<<16 | 'L'<<8 | 'C'
	TagMorx Tag = 'm'<<24 | 'o'<<16 | 'r'<<8 | 'x'
)

// Limits of a COLR v1 paint graph walk and of its gradients. They bound the
// work a hostile font can ask for; the numbers are far above what real fonts
// use.
const (
	maxPaintDepth = 64
	maxPaintNodes = 1 << 16
	maxColorStops = 256
	maxWalkWork   = 1 << 26 // variation regions read by one walk
)

// ForegroundColor is the palette index that means "the colour of the text"
// instead of a palette entry, in COLR layers, solid paints and colour stops.
const ForegroundColor = 0xFFFF

// Color is an sRGB colour with straight (not premultiplied) alpha.
type Color struct{ R, G, B, A uint8 }

// ColorFormats is a set of the colour representations a glyph has in a face.
type ColorFormats uint8

// The colour representations a face can hold for a glyph. A glyph may have
// several; the consumer picks the one it draws (the order COLR, bitmap, SVG
// is what browsers use).
const (
	ColorLayers ColorFormats = 1 << iota // COLR version 0 layers
	ColorPaint                           // COLR version 1 paint graph
	ColorBitmap                          // a sbix or CBDT bitmap in some strike
	ColorSVG                             // an SVG document
)

// ColorLayer is one layer of a COLR version 0 glyph: draw the outline of
// Glyph in palette colour PaletteIndex ([ForegroundColor] means the text colour).
type ColorLayer struct {
	Glyph        GlyphID
	PaletteIndex uint16
}

// colrTable is the parsed header of a COLR table. Records stay in the bytes.
type colrTable struct {
	data     []byte
	version  int
	nBase    int // v0 base glyph records
	baseOff  int
	layerOff int // v0 layer records
	nLayers  int
	// v1; zero when absent
	baseList  int // offset of BaseGlyphList
	nBaseV1   int
	layerList int // offset of LayerList
	nLayerV1  int
	clipList  int
	nClips    int
	varMap    varstore.IndexMap
	store     *varstore.Store
}

func parseColr(t []byte) *colrTable {
	if len(t) < 14 {
		return nil
	}
	c := &colrTable{data: t, version: u16(t, 0)}
	if c.version > 1 {
		return nil
	}
	n, bo, lo, nl := u16(t, 2), u32(t, 4), u32(t, 8), u16(t, 12)
	if have(t, bo, 6*n) {
		c.nBase, c.baseOff = n, bo
	}
	if have(t, lo, 4*nl) {
		c.nLayers, c.layerOff = nl, lo
	}
	if c.version == 0 || len(t) < 34 {
		return c
	}
	if o := u32(t, 14); o != 0 && have(t, o, 4) {
		if k := u32(t, o); have(t, o+4, 6*k) {
			c.baseList, c.nBaseV1 = o, k
		}
	}
	if o := u32(t, 18); o != 0 && have(t, o, 4) {
		if k := u32(t, o); have(t, o+4, 4*k) {
			c.layerList, c.nLayerV1 = o, k
		}
	}
	if o := u32(t, 22); o != 0 && have(t, o, 5) && t[o] == 1 {
		if k := u32(t, o+1); have(t, o+5, 7*k) {
			c.clipList, c.nClips = o, k
		}
	}
	if o := u32(t, 26); o != 0 && o < len(t) {
		if m, err := varstore.ParseIndexMap(t[o:]); err == nil {
			c.varMap = m
		}
	}
	if o := u32(t, 30); o != 0 && o < len(t) {
		if s, err := varstore.Parse(t[o:]); err == nil {
			c.store = s
		}
	}
	return c
}

// findBase binary-searches fixed-size records (glyph ID first) in [off, off+n*size).
func findGlyphRecord(t []byte, off, n, size int, g GlyphID) (int, bool) {
	lo, hi := 0, n
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		v := u16(t, off+m*size)
		switch {
		case v < int(g):
			lo = m + 1
		case v > int(g):
			hi = m
		default:
			return off + m*size, true
		}
	}
	return 0, false
}

// colrOf returns the face's parsed COLR table, or nil.
func (f *Face) colrOf() *colrTable {
	f.colrOnce.Do(func() { f.colr = parseColr(f.Table(TagCOLR)) })
	return f.colr
}

// Colors gives access to the COLR table of the face, at its default design.
// It returns nil when the face has no usable COLR table; every method of a
// nil *Colors reports nothing. The result is immutable and safe for
// concurrent use.
func (f *Face) Colors() *Colors {
	t := f.colrOf()
	if t == nil {
		return nil
	}
	return &Colors{t: t, face: f}
}

// Colors gives access to the COLR table of the instance's face, with the
// variable paints (COLR version 1 Var formats) resolved at the instance's
// coordinates. It returns nil when the face has no usable COLR table.
func (in *Instance) Colors() *Colors {
	t := in.face.colrOf()
	if t == nil {
		return nil
	}
	c := &Colors{t: t, face: in.face}
	if in.active {
		c.coords = in.coords
	}
	return c
}

// Colors reads colour glyphs from a COLR table: version 0 layer lists and
// version 1 paint graphs. Obtain it from [Face.Colors] or [Instance.Colors].
// All methods are safe on a nil *Colors and for concurrent use.
type Colors struct {
	t      *colrTable
	face   *Face
	coords []int16
	work   *int // set while walking: variation regions that may still be read
}

// Version returns the table version, 0 or 1; 0 for a nil *Colors.
func (c *Colors) Version() int {
	if c == nil {
		return 0
	}
	return c.t.version
}

// AppendLayers appends the version 0 layers of g, bottom layer first, to dst
// and returns it. ok is false when g has no version 0 record.
func (c *Colors) AppendLayers(dst []ColorLayer, g GlyphID) (_ []ColorLayer, ok bool) {
	if c == nil {
		return dst, false
	}
	t := c.t
	r, found := findGlyphRecord(t.data, t.baseOff, t.nBase, 6, g)
	if !found {
		return dst, false
	}
	first, n := u16(t.data, r+2), u16(t.data, r+4)
	if first+n > t.nLayers {
		return dst, false
	}
	for i := first; i < first+n; i++ {
		p := t.layerOff + 4*i
		dst = append(dst, ColorLayer{GlyphID(u16(t.data, p)), uint16(u16(t.data, p+2))})
	}
	return dst, true
}

// HasLayers reports whether g has a version 0 layer record.
func (c *Colors) HasLayers(g GlyphID) bool {
	if c == nil {
		return false
	}
	_, ok := findGlyphRecord(c.t.data, c.t.baseOff, c.t.nBase, 6, g)
	return ok
}

// Root returns the root of the version 1 paint graph of g.
func (c *Colors) Root(g GlyphID) (PaintRef, bool) {
	if c == nil || c.t.nBaseV1 == 0 {
		return PaintRef{}, false
	}
	t := c.t
	r, ok := findGlyphRecord(t.data, t.baseList+4, t.nBaseV1, 6, g)
	if !ok {
		return PaintRef{}, false
	}
	off := t.baseList + u32(t.data, r+2)
	if off <= 0 || off >= len(t.data) {
		return PaintRef{}, false
	}
	return PaintRef{uint32(off)}, true
}

// HasPaint reports whether g has a version 1 paint graph.
func (c *Colors) HasPaint(g GlyphID) bool {
	_, ok := c.Root(g)
	return ok
}

// ClipBox returns the clip box of g's paint graph: nothing the graph draws
// lies outside it. ok is false when the font gives g none.
func (c *Colors) ClipBox(g GlyphID) (Rect, bool) {
	if c == nil || c.t.nClips == 0 {
		return Rect{}, false
	}
	t := c.t
	base := t.clipList + 5
	lo, hi := 0, t.nClips
	for lo < hi {
		m := int(uint(lo+hi) >> 1)
		r := base + 7*m
		switch {
		case int(g) < u16(t.data, r):
			hi = m
		case int(g) > u16(t.data, r+2):
			lo = m + 1
		default:
			off := t.clipList + u24(t.data, r+4)
			if !have(t.data, off, 9) {
				return Rect{}, false
			}
			b := Rect{float32(i16(t.data, off+1)), float32(i16(t.data, off+3)), float32(i16(t.data, off+5)), float32(i16(t.data, off+7))}
			switch t.data[off] {
			case 1:
			case 2:
				if !have(t.data, off, 13) {
					return Rect{}, false
				}
				vb := u32(t.data, off+9)
				b.MinX += c.delta(vb, 0)
				b.MinY += c.delta(vb, 1)
				b.MaxX += c.delta(vb, 2)
				b.MaxY += c.delta(vb, 3)
			default:
				return Rect{}, false
			}
			return b, true
		}
	}
	return Rect{}, false
}

// delta returns the variation delta of field k of a record whose
// varIndexBase is base, in the field's own units; 0 when the face is not
// varied, base is 0xFFFFFFFF or the font has no store.
func (c *Colors) delta(base, k int) float32 {
	if len(c.coords) == 0 || base == 0xFFFFFFFF || c.t.store == nil {
		return 0
	}
	idx := base + k
	var outer, inner int
	if c.t.varMap.Len() > 0 {
		outer, inner = c.t.varMap.Lookup(idx)
	} else {
		outer, inner = idx>>16, idx&0xFFFF
	}
	if c.work != nil {
		if *c.work <= 0 {
			return 0
		}
		*c.work -= c.t.store.NumRegions(outer) * c.t.store.AxisCount()
	}
	return float32(c.t.store.Delta(outer, inner, c.coords))
}

// PaintRef names one node of a paint graph. The zero value names nothing.
type PaintRef struct{ off uint32 }

// IsZero reports whether the reference names no paint.
func (r PaintRef) IsZero() bool { return r.off == 0 }

// PaintKind is the kind of a [Paint]. The many table formats collapse to
// these: the Var formats are the same kind as their plain ones with the
// deltas applied, and every transform format is a [PaintTransform] whose
// matrix is already resolved.
type PaintKind uint8

// Paint kinds.
const (
	PaintColrLayers     PaintKind = iota + 1 // Layers: children LayerList[FirstLayer : FirstLayer+NumLayers], bottom first
	PaintSolid                               // fill with PaletteIndex at Alpha
	PaintLinearGradient                      // fill with a linear gradient
	PaintRadialGradient                      // fill with a radial gradient
	PaintSweepGradient                       // fill with a sweep gradient
	PaintGlyph                               // fill the outline of Glyph with the child paint (clip, then paint)
	PaintColrGlyph                           // the paint graph of another base glyph, Glyph
	PaintTransform                           // the child paint under Matrix
	PaintComposite                           // composite Source over Backdrop with Mode
)

// Extend says how a gradient continues outside its colour line.
type Extend uint8

// Gradient extend modes.
const (
	ExtendPad Extend = iota
	ExtendRepeat
	ExtendReflect
)

// CompositeMode is a PaintComposite mode, numbered as in the COLR table:
// Porter-Duff operators first, then the separable and non-separable blend
// modes of CSS Compositing.
type CompositeMode uint8

// Composite modes.
const (
	CompositeClear CompositeMode = iota
	CompositeSrc
	CompositeDest
	CompositeSrcOver
	CompositeDestOver
	CompositeSrcIn
	CompositeDestIn
	CompositeSrcOut
	CompositeDestOut
	CompositeSrcAtop
	CompositeDestAtop
	CompositeXor
	CompositePlus
	CompositeScreen
	CompositeOverlay
	CompositeDarken
	CompositeLighten
	CompositeColorDodge
	CompositeColorBurn
	CompositeHardLight
	CompositeSoftLight
	CompositeDifference
	CompositeExclusion
	CompositeMultiply
	CompositeHue
	CompositeSaturation
	CompositeColor
	CompositeLuminosity
)

// Paint is one decoded node of a paint graph. Which fields mean something
// depends on Kind, as listed there; the others are zero. Lengths are font
// units, angles degrees counter-clockwise from the positive x axis, alphas
// 0 to 1.
type Paint struct {
	Kind   PaintKind
	Format uint8 // the table's paint format number, 1 to 32

	// PaintColrLayers.
	FirstLayer, NumLayers int

	// PaintSolid, and for gradients the colour line.
	PaletteIndex uint16
	Alpha        float32

	// Gradients: the colour line and its geometry. Linear: (X0,Y0) to
	// (X1,Y1) with (X2,Y2) fixing the rotation of the gradient normal.
	// Radial: circle (X0,Y0,R0) to circle (X1,Y1,R1). Sweep: centre
	// (X0,Y0), angles StartAngle to EndAngle.
	Extend               Extend
	NumStops             int
	X0, Y0, X1, Y1       float32
	X2, Y2, R0, R1       float32
	StartAngle, EndAngle float32

	// PaintGlyph and PaintColrGlyph.
	Glyph GlyphID
	// PaintGlyph and PaintTransform: the paint to fill with / transform.
	Child PaintRef

	// PaintTransform.
	Matrix Affine // the COLR Affine2x3: A=xx, B=yx, C=xy, D=yy, E=dx, F=dy

	// PaintComposite.
	Mode             CompositeMode
	Source, Backdrop PaintRef

	stops  int // offset of the first stop
	varNum bool
	work   *int // what the walk that read the paint may still spend on deltas
}

// ColorStop is one stop of a gradient's colour line.
type ColorStop struct {
	Offset       float32
	PaletteIndex uint16 // [ForegroundColor] means the text colour
	Alpha        float32
}

// Paint decodes the node ref names. It does not follow children. It returns
// an error wrapping [ErrInvalidFont] when the node lies outside the table or
// has an unknown format.
func (c *Colors) Paint(ref PaintRef) (Paint, error) {
	var p Paint
	if c == nil || ref.IsZero() {
		return p, fmt.Errorf("%w: no paint", ErrInvalidArgument)
	}
	t := c.t.data
	o := int(ref.off)
	if o >= len(t) {
		return p, invalid("COLR", "paint outside the table")
	}
	f := int(t[o])
	p.Format = uint8(f)
	p.work = c.work
	bad := func() (Paint, error) { return Paint{}, invalid("COLR", "paint shorter than its format") }
	sub := func(at int) PaintRef { return PaintRef{uint32(o + u24(t, at))} }
	switch f {
	case 1:
		if !have(t, o, 6) {
			return bad()
		}
		p.Kind, p.NumLayers, p.FirstLayer = PaintColrLayers, u8(t, o+1), u32(t, o+2)
	case 2, 3:
		if !have(t, o, 5) || f == 3 && !have(t, o, 9) {
			return bad()
		}
		p.Kind, p.PaletteIndex, p.Alpha = PaintSolid, uint16(u16(t, o+1)), f2dot14(t, o+3)
		if f == 3 {
			vb := u32(t, o+5)
			p.Alpha += c.delta(vb, 0) / 16384
		}
		p.Alpha = clamp01(p.Alpha)
	case 4, 5:
		n := 16
		if f == 5 {
			n = 20
		}
		if !have(t, o, n) {
			return bad()
		}
		p.Kind = PaintLinearGradient
		if !c.colorLine(&p, o, f == 5) {
			return bad()
		}
		p.X0, p.Y0, p.X1, p.Y1 = fw(t, o+4), fw(t, o+6), fw(t, o+8), fw(t, o+10)
		p.X2, p.Y2 = fw(t, o+12), fw(t, o+14)
		if f == 5 {
			vb := u32(t, o+16)
			p.X0 += c.delta(vb, 0)
			p.Y0 += c.delta(vb, 1)
			p.X1 += c.delta(vb, 2)
			p.Y1 += c.delta(vb, 3)
			p.X2 += c.delta(vb, 4)
			p.Y2 += c.delta(vb, 5)
		}
	case 6, 7:
		n := 16
		if f == 7 {
			n = 20
		}
		if !have(t, o, n) {
			return bad()
		}
		p.Kind = PaintRadialGradient
		if !c.colorLine(&p, o, f == 7) {
			return bad()
		}
		p.X0, p.Y0, p.R0 = fw(t, o+4), fw(t, o+6), float32(u16(t, o+8))
		p.X1, p.Y1, p.R1 = fw(t, o+10), fw(t, o+12), float32(u16(t, o+14))
		if f == 7 {
			vb := u32(t, o+16)
			p.X0 += c.delta(vb, 0)
			p.Y0 += c.delta(vb, 1)
			p.R0 += c.delta(vb, 2)
			p.X1 += c.delta(vb, 3)
			p.Y1 += c.delta(vb, 4)
			p.R1 += c.delta(vb, 5)
		}
	case 8, 9:
		n := 12
		if f == 9 {
			n = 16
		}
		if !have(t, o, n) {
			return bad()
		}
		p.Kind = PaintSweepGradient
		if !c.colorLine(&p, o, f == 9) {
			return bad()
		}
		p.X0, p.Y0 = fw(t, o+4), fw(t, o+6)
		a0, a1 := f2dot14(t, o+8), f2dot14(t, o+10)
		if f == 9 {
			vb := u32(t, o+12)
			p.X0 += c.delta(vb, 0)
			p.Y0 += c.delta(vb, 1)
			a0 += c.delta(vb, 2) / 16384
			a1 += c.delta(vb, 3) / 16384
		}
		p.StartAngle, p.EndAngle = a0*180, a1*180
	case 10:
		if !have(t, o, 6) {
			return bad()
		}
		p.Kind, p.Child, p.Glyph = PaintGlyph, sub(o+1), GlyphID(u16(t, o+4))
	case 11:
		if !have(t, o, 3) {
			return bad()
		}
		p.Kind, p.Glyph = PaintColrGlyph, GlyphID(u16(t, o+1))
	case 12, 13:
		if !have(t, o, 7) {
			return bad()
		}
		p.Kind, p.Child = PaintTransform, sub(o+1)
		m := o + u24(t, o+4)
		n := 24
		if f == 13 {
			n = 28
		}
		if m <= o || !have(t, m, n) {
			return bad()
		}
		a := [6]float32{fx(t, m), fx(t, m+4), fx(t, m+8), fx(t, m+12), fx(t, m+16), fx(t, m+20)}
		if f == 13 {
			vb := u32(t, m+24)
			for i := range a {
				a[i] += c.delta(vb, i) / 65536
			}
		}
		p.Matrix = Affine{a[0], a[1], a[2], a[3], a[4], a[5]}
	case 14, 15:
		if !have(t, o, 8+4*(f-14)) {
			return bad()
		}
		p.Kind, p.Child = PaintTransform, sub(o+1)
		dx, dy := fw(t, o+4), fw(t, o+6)
		if f == 15 {
			vb := u32(t, o+8)
			dx += c.delta(vb, 0)
			dy += c.delta(vb, 1)
		}
		p.Matrix = Affine{1, 0, 0, 1, dx, dy}
	case 16, 17, 18, 19, 20, 21, 22, 23:
		// Scale: X and Y, optionally about a centre, or one uniform factor.
		uniform := f >= 20
		around := f == 18 || f == 19 || f == 22 || f == 23
		isVar := f&1 == 1
		n := 4 // format, paint offset
		if uniform {
			n += 2
		} else {
			n += 4
		}
		if around {
			n += 4
		}
		if !have(t, o, n+4*b2i(isVar)) {
			return bad()
		}
		p.Kind, p.Child = PaintTransform, sub(o+1)
		pos := o + 4
		var sx, sy, cx, cy float32
		sx = f2dot14(t, pos)
		pos += 2
		if uniform {
			sy = sx
		} else {
			sy = f2dot14(t, pos)
			pos += 2
		}
		if around {
			cx, cy = fw(t, pos), fw(t, pos+2)
			pos += 4
		}
		if isVar {
			vb := u32(t, pos)
			k := 0
			sx += c.delta(vb, k) / 16384
			k++
			if uniform {
				sy = sx
			} else {
				sy += c.delta(vb, k) / 16384
				k++
			}
			if around {
				cx += c.delta(vb, k)
				cy += c.delta(vb, k+1)
			}
		}
		p.Matrix = aroundCenter(Affine{sx, 0, 0, sy, 0, 0}, cx, cy)
	case 24, 25, 26, 27:
		around := f >= 26
		isVar := f&1 == 1
		n := 6
		if around {
			n += 4
		}
		if !have(t, o, n+4*b2i(isVar)) {
			return bad()
		}
		p.Kind, p.Child = PaintTransform, sub(o+1)
		a := f2dot14(t, o+4)
		var cx, cy float32
		pos := o + 6
		if around {
			cx, cy = fw(t, pos), fw(t, pos+2)
			pos += 4
		}
		if isVar {
			vb := u32(t, pos)
			a += c.delta(vb, 0) / 16384
			if around {
				cx += c.delta(vb, 1)
				cy += c.delta(vb, 2)
			}
		}
		sin, cos := sinCosHalfTurns(float64(a))
		p.Matrix = aroundCenter(Affine{float32(cos), float32(sin), float32(-sin), float32(cos), 0, 0}, cx, cy)
	case 28, 29, 30, 31:
		around := f >= 30
		isVar := f&1 == 1
		n := 8
		if around {
			n += 4
		}
		if !have(t, o, n+4*b2i(isVar)) {
			return bad()
		}
		p.Kind, p.Child = PaintTransform, sub(o+1)
		ax, ay := f2dot14(t, o+4), f2dot14(t, o+6)
		var cx, cy float32
		pos := o + 8
		if around {
			cx, cy = fw(t, pos), fw(t, pos+2)
			pos += 4
		}
		if isVar {
			vb := u32(t, pos)
			ax += c.delta(vb, 0) / 16384
			ay += c.delta(vb, 1) / 16384
			if around {
				cx += c.delta(vb, 2)
				cy += c.delta(vb, 3)
			}
		}
		sx, cxs := sinCosHalfTurns(float64(ax))
		sy, cys := sinCosHalfTurns(float64(ay))
		// Skew along x tilts the y axis, counter-clockwise: x' = x - tan(ax)*y.
		tx, ty := safeDiv(sx, cxs), safeDiv(sy, cys)
		p.Matrix = aroundCenter(Affine{1, float32(ty), float32(-tx), 1, 0, 0}, cx, cy)
	case 32:
		if !have(t, o, 8) {
			return bad()
		}
		p.Kind = PaintComposite
		p.Source, p.Mode, p.Backdrop = sub(o+1), CompositeMode(t[o+4]), sub(o+5)
	default:
		return Paint{}, invalid("COLR", "unknown paint format")
	}
	return p, nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func clamp01(v float32) float32 { return max(0, min(1, v)) }

func fw(t []byte, off int) float32      { return float32(i16(t, off)) }
func f2dot14(t []byte, off int) float32 { return float32(i16(t, off)) / 16384 }
func fx(t []byte, off int) float32      { return float32(i32(t, off)) / 65536 }
func safeDiv(a, b float64) float64 {
	if b == 0 {
		return 0
	}
	return a / b
}

// aroundCenter returns the matrix that applies m (a linear matrix) about the
// point (cx, cy): translate to the centre, apply m, translate back.
func aroundCenter(m Affine, cx, cy float32) Affine {
	x, y := float64(cx), float64(cy)
	xx, yx, xy, yy := float64(m.A), float64(m.B), float64(m.C), float64(m.D)
	m.E = float32(x - (float64(xx*x) + float64(xy*y)))
	m.F = float32(y - (float64(yx*x) + float64(yy*y)))
	return m
}

// sinCosHalfTurns returns the sine and cosine of an angle given in half
// turns (1 is 180 degrees). It uses plain float64 arithmetic with explicit
// roundings, so every architecture gives the same bits; math.Sin may differ
// in the last place between machines that fuse multiply-adds.
func sinCosHalfTurns(h float64) (sin, cos float64) {
	// Reduce to the nearest multiple of a quarter turn, quadrant q.
	h = math.Mod(h, 2)
	q := math.Floor(float64(h*2) + 0.5) // quarter-turns
	r := (h - float64(q*0.5)) * math.Pi // remainder in [-pi/4, pi/4]
	r2 := float64(r * r)
	// Taylor series to degree 17 / 16; the remainder is below pi/4, so the
	// truncation error is under 1e-17.
	s, c := r, 1.0
	ts, tc := r, 1.0
	for k := 1; k <= 8; k++ {
		tc = -float64(tc*r2) / float64((2*k-1)*(2*k))
		ts = -float64(ts*r2) / float64((2*k)*(2*k+1))
		c += tc
		s += ts
	}
	switch int(q) & 3 {
	case 0:
		return s, c
	case 1:
		return c, -s
	case 2:
		return -s, -c
	}
	return -c, s
}

// colorLine reads the colour line of the gradient paint at o into p. A line
// longer than 256 stops is refused.
func (c *Colors) colorLine(p *Paint, o int, isVar bool) bool {
	t := c.t.data
	l := o + u24(t, o+1)
	if l <= o {
		return false
	}
	size := 6
	if isVar {
		size = 10
	}
	n := u16(t, l+1)
	if !have(t, l, 3+n*size) || n > maxColorStops {
		return false
	}
	p.Extend = Extend(min(t[l], 2))
	p.NumStops = n
	p.stops = l + 3
	p.varNum = isVar
	return true
}

// AppendStops appends the colour stops of a gradient paint to dst, sorted by
// offset (stops of equal offset keep the table's order), with variations
// applied, and returns it. Other kinds append nothing.
func (c *Colors) AppendStops(dst []ColorStop, p *Paint) []ColorStop {
	if c == nil || p.NumStops == 0 || p.stops == 0 {
		return dst
	}
	t := c.t.data
	if p.work != nil {
		walking := *c
		walking.work = p.work
		c = &walking
	}
	size := 6
	if p.varNum {
		size = 10
	}
	base := len(dst)
	for i := range p.NumStops {
		r := p.stops + i*size
		s := ColorStop{Offset: f2dot14(t, r), PaletteIndex: uint16(u16(t, r+2)), Alpha: f2dot14(t, r+4)}
		if p.varNum {
			vb := u32(t, r+6)
			s.Offset += c.delta(vb, 0) / 16384
			s.Alpha += c.delta(vb, 1) / 16384
		}
		s.Alpha = clamp01(s.Alpha)
		dst = append(dst, s)
		// Insertion sort: colour lines are short and nearly sorted.
		for j := len(dst) - 1; j > base && dst[j].Offset < dst[j-1].Offset; j-- {
			dst[j], dst[j-1] = dst[j-1], dst[j]
		}
	}
	return dst
}

// Layer returns the paint at index i of the table's LayerList, which
// PaintColrLayers nodes address as FirstLayer plus 0 to NumLayers-1.
func (c *Colors) Layer(i int) (PaintRef, error) {
	if c == nil || i < 0 || i >= c.t.nLayerV1 {
		return PaintRef{}, invalid("COLR", "layer index outside the layer list")
	}
	off := c.t.layerList + u32(c.t.data, c.t.layerList+4+4*i)
	if off <= c.t.layerList || off >= len(c.t.data) {
		return PaintRef{}, invalid("COLR", "layer paint outside the table")
	}
	return PaintRef{uint32(off)}, nil
}

// children returns how many children p has, and child i of it.
func (c *Colors) childCount(p *Paint) int {
	switch p.Kind {
	case PaintColrLayers:
		return p.NumLayers
	case PaintGlyph, PaintTransform, PaintColrGlyph:
		return 1
	case PaintComposite:
		return 2
	}
	return 0
}

func (c *Colors) child(p *Paint, i int) (PaintRef, bool) {
	switch p.Kind {
	case PaintColrLayers:
		r, err := c.Layer(p.FirstLayer + i)
		return r, err == nil
	case PaintGlyph, PaintTransform:
		return p.Child, true
	case PaintColrGlyph:
		return c.Root(p.Glyph)
	case PaintComposite:
		if i == 0 {
			return p.Backdrop, true
		}
		return p.Source, true
	}
	return PaintRef{}, false
}

// Walk visits the paint graph below root in painting order: a node before its
// children, the layers of PaintColrLayers bottom to top, the backdrop of a
// composite before its source, and a PaintColrGlyph followed by the graph it
// refers to. depth is 0 for root. When visit returns false the node's
// children are skipped; Walk goes on with the next sibling.
//
// Walk uses no recursion and no allocation. A graph deeper than 24 levels, or
// one that reaches more than 4096 nodes (a shared sub-graph counts each time
// it is reached, which also stops cycles), ends the walk with an error
// wrapping [ErrLimit]; a child that lies outside the table or has an unknown
// format ends it with one wrapping [ErrInvalidFont]. A missing target of a
// PaintColrGlyph is skipped silently.
func (c *Colors) Walk(root PaintRef, visit func(depth int, p Paint) bool) error {
	if c == nil || root.IsZero() {
		return fmt.Errorf("%w: no paint", ErrInvalidArgument)
	}
	type frame struct {
		p    Paint
		next int
		n    int
	}
	var stack [maxPaintDepth]frame
	sp := -1
	nodes := 0
	ref := root
	// A node's variation deltas cost what the font gives their regions, and
	// the graph can reach tens of thousands of nodes.
	var work *int
	if len(c.coords) != 0 {
		walking := *c
		work = new(int)
		*work = maxWalkWork
		walking.work = work
		c = &walking
	}
	for {
		nodes++
		if nodes > maxPaintNodes {
			return fmt.Errorf("%w: paint graph has more than %d nodes", ErrLimit, maxPaintNodes)
		}
		p, err := c.Paint(ref)
		if err != nil {
			return err
		}
		if work != nil && *work <= 0 {
			return fmt.Errorf("%w: paint graph has too many variation deltas", ErrLimit)
		}
		if sp+1 >= maxPaintDepth {
			return fmt.Errorf("%w: paint graph deeper than %d", ErrLimit, maxPaintDepth)
		}
		descend := visit(sp+1, p)
		if descend {
			if n := c.childCount(&p); n > 0 {
				sp++
				stack[sp] = frame{p: p, n: n}
			}
		}
		// Find the next node: the next unvisited child up the stack.
		found := false
		for sp >= 0 {
			fr := &stack[sp]
			if fr.next >= fr.n {
				sp--
				continue
			}
			i := fr.next
			fr.next++
			r, ok := c.child(&fr.p, i)
			if !ok {
				if fr.p.Kind == PaintColrGlyph {
					continue
				}
				return invalid("COLR", "child paint outside the table")
			}
			ref, found = r, true
			break
		}
		if !found {
			return nil
		}
	}
}

// Palettes.

type cpalTable struct {
	data       []byte
	nEntries   int
	nPalettes  int
	nColors    int
	colorsOff  int
	indicesOff int
	typesOff   int // v1, 0 when absent
}

func parseCpal(t []byte) *cpalTable {
	if len(t) < 12 {
		return nil
	}
	v := u16(t, 0)
	if v > 1 {
		return nil
	}
	c := &cpalTable{data: t, nEntries: u16(t, 2), nPalettes: u16(t, 4), nColors: u16(t, 6), colorsOff: u32(t, 8)}
	c.indicesOff = 12
	if c.nPalettes == 0 || c.nEntries > c.nColors || !have(t, 12, 2*c.nPalettes) || !have(t, c.colorsOff, 4*c.nColors) {
		return nil
	}
	if v == 1 {
		if o := 12 + 2*c.nPalettes; have(t, o, 12) {
			if to := u32(t, o); to != 0 && have(t, to, 4*c.nPalettes) {
				c.typesOff = to
			}
		}
	}
	return c
}

func (f *Face) cpalOf() *cpalTable {
	f.cpalOnce.Do(func() { f.cpal = parseCpal(f.Table(TagCPAL)) })
	return f.cpal
}

// NumPalettes returns how many colour palettes the face's CPAL table holds,
// or 0 when it has none.
func (f *Face) NumPalettes() int {
	if c := f.cpalOf(); c != nil {
		return c.nPalettes
	}
	return 0
}

// PaletteFlags describe what background a palette suits.
type PaletteFlags uint8

// Palette flags (CPAL version 1).
const (
	PaletteLight PaletteFlags = 1 << iota // usable on a light background
	PaletteDark                           // usable on a dark background
)

// PaletteFlags returns the flags of palette i; 0 when the table is version 0
// or i is out of range.
func (f *Face) PaletteFlags(i int) PaletteFlags {
	c := f.cpalOf()
	if c == nil || c.typesOff == 0 || i < 0 || i >= c.nPalettes {
		return 0
	}
	return PaletteFlags(u32(c.data, c.typesOff+4*i) & 3)
}

// AppendPalette appends the colours of palette i to dst and returns it. The
// error wraps [ErrInvalidArgument] when i is out of range or the face has no
// CPAL table.
func (f *Face) AppendPalette(dst []Color, i int) ([]Color, error) {
	c := f.cpalOf()
	if c == nil || i < 0 || i >= c.nPalettes {
		return dst, fmt.Errorf("%w: palette %d", ErrInvalidArgument, i)
	}
	first := u16(c.data, c.indicesOff+2*i)
	for e := range c.nEntries {
		if first+e >= c.nColors {
			return dst, invalid("CPAL", "palette runs past the colour records")
		}
		p := c.colorsOff + 4*(first+e)
		dst = append(dst, Color{R: c.data[p+2], G: c.data[p+1], B: c.data[p], A: c.data[p+3]})
	}
	return dst, nil
}

// PaletteColor returns entry of palette i. ok is false when either is out of
// range, which includes [ForegroundColor].
func (f *Face) PaletteColor(i int, entry uint16) (Color, bool) {
	c := f.cpalOf()
	if c == nil || i < 0 || i >= c.nPalettes || int(entry) >= c.nEntries {
		return Color{}, false
	}
	idx := u16(c.data, c.indicesOff+2*i) + int(entry)
	if idx >= c.nColors {
		return Color{}, false
	}
	p := c.colorsOff + 4*idx
	return Color{R: c.data[p+2], G: c.data[p+1], B: c.data[p], A: c.data[p+3]}, true
}
