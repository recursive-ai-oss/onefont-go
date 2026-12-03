package onefont

import (
	"fmt"
	"math"
)

// GlyphPoint is one point of a TrueType glyph in font units. A point's
// coordinates are whole numbers in the font's default design; at an instance
// of a variable font they are what gvar made of them, which can be fractional.
type GlyphPoint struct {
	X, Y    float32
	OnCurve bool // the point is on the outline; otherwise it is a quadratic control point
}

// ComponentFlags are the flags of one component of a composite glyph
// (OpenType glyf, "Composite glyph description").
type ComponentFlags uint16

// Component flags a hinting program or a glyph assembler reads. The flags
// that say how the record is laid out (argument size, transform kind, more
// components) are left out: [GlyphComponent] already holds what they decode to.
const (
	// ComponentArgsAreXY says Arg1 and Arg2 are an x and y offset; without
	// it they are the point numbers to match (Arg1 in the glyph built so far,
	// Arg2 in this component).
	ComponentArgsAreXY ComponentFlags = 0x0002
	// ComponentRoundXYToGrid asks that the offset be rounded to the pixel
	// grid when the glyph is hinted.
	ComponentRoundXYToGrid ComponentFlags = 0x0004
	// ComponentUseMyMetrics asks that the composite take this component's
	// advance and side bearing.
	ComponentUseMyMetrics ComponentFlags = 0x0200
	// ComponentOverlapCompound says the components overlap.
	ComponentOverlapCompound ComponentFlags = 0x0400
	// ComponentScaledOffset says the offset is scaled by the component's
	// transform.
	ComponentScaledOffset ComponentFlags = 0x0800
	// ComponentUnscaledOffset says the offset is not scaled (the default
	// when neither this nor ComponentScaledOffset is set).
	ComponentUnscaledOffset ComponentFlags = 0x1000
)

// GlyphComponent is one component of a composite glyph.
type GlyphComponent struct {
	Glyph GlyphID
	Flags ComponentFlags
	// Arg1 and Arg2 are the component's offset, or the point numbers to
	// match; see [ComponentArgsAreXY].
	Arg1, Arg2 int32
	// XX, XY, YX and YY are the component's 2x2 transform: a point (x, y) of
	// the component becomes (XX*x + YX*y, XY*x + YY*y). The identity is
	// 1, 0, 0, 1.
	XX, XY, YX, YY float32
	// FirstPoint and NumPoints say which of the description's Points belong to
	// this component, after it has been transformed and placed.
	FirstPoint, NumPoints int
}

// GlyphDescription is a TrueType glyph the way a hinting program sees it:
// the points with their contours, the four phantom points, and the glyph's
// own instructions, all in unscaled font units. It is what the glyf table
// holds, with composites assembled; nothing is hinted or scaled.
type GlyphDescription struct {
	// Points are the outline's points, those of a composite's components
	// placed in order, without the phantom points.
	Points []GlyphPoint
	// Ends holds, for each contour, the index in Points of its last point.
	Ends []int
	// Phantom are the four phantom points hinting moves with the glyph, in
	// the order the TrueType instruction set numbers them after the last
	// point: the origin (left side bearing point), the advance point, the top
	// and the bottom. The origin is at (xMin - left side bearing, 0) and the
	// advance point an advance width to its right. The top and bottom
	// are on the y axis at the font's hhea ascender and descender: the font's
	// vertical metrics, which this package does not read, are not used.
	Phantom [4]GlyphPoint
	// Instructions is the glyph's own program: that of a simple glyph, or the
	// one a composite runs after its components are placed. It is empty for a
	// glyph without instructions. It is a view into the font's bytes.
	Instructions []byte
	// Components lists a composite glyph's components in order; it is nil
	// for a simple glyph. A component's own instructions are in its own
	// description ([Face.GlyphDescription] of its Glyph).
	Components []GlyphComponent
}

// IsComposite reports whether the glyph is built from components.
func (d *GlyphDescription) IsComposite() bool { return d.Components != nil }

// HintingTables are the tables a TrueType hinting program runs on, read from
// a face. Slices are views into the font's bytes except ControlValues.
type HintingTables struct {
	// FontProgram is the fpgm table: run once per font to define functions.
	FontProgram []byte
	// PrepProgram is the prep table: run for each size.
	PrepProgram []byte
	// ControlValues is the cvt table's values in font units. cvar is not
	// applied, so an instance of a variable font has the default values.
	ControlValues []int16
	// Gasp is the gasp table's ranges: how to render at which sizes.
	Gasp []GaspRange
	// MaxProfile holds the maxp limits for a program's storage.
	MaxProfile MaxProfile
}

// GaspRange is one row of the gasp table: it applies to sizes up to MaxPPEM
// pixels per em (0xFFFF ends the list) and Flags tell how to render them.
type GaspRange struct {
	MaxPPEM uint16
	// Flags are the gasp behaviour flags: 1 grid-fit, 2 grayscale, 4 symmetric
	// grid-fit, 8 symmetric smoothing.
	Flags uint16
}

// MaxProfile holds the limits the version 1.0 maxp table gives a TrueType
// interpreter. A font with a version 0.5 maxp or no maxp has zeros.
type MaxProfile struct {
	MaxZones              int
	MaxTwilightPoints     int
	MaxStorage            int
	MaxFunctionDefs       int
	MaxInstructionDefs    int
	MaxStackElements      int
	MaxSizeOfInstructions int
}

// Hinting returns the tables TrueType instructions run on. Tables a font
// lacks are empty, so a font without hinting gives the zero value, and
// damaged tables are read as far as they go.
func (f *Face) Hinting() HintingTables {
	h := HintingTables{
		FontProgram: f.Table(MakeTag("fpgm")),
		PrepProgram: f.Table(MakeTag("prep")),
	}
	if cvt := f.Table(MakeTag("cvt ")); len(cvt) >= 2 {
		h.ControlValues = make([]int16, len(cvt)/2)
		for i := range h.ControlValues {
			h.ControlValues[i] = int16(i16(cvt, 2*i))
		}
	}
	if g := f.Table(MakeTag("gasp")); len(g) >= 4 {
		n := min(u16(g, 2), (len(g)-4)/4)
		for i := range n {
			h.Gasp = append(h.Gasp, GaspRange{uint16(u16(g, 4+4*i)), uint16(u16(g, 6+4*i))})
		}
	}
	if m := f.Table(TagMaxp); len(m) >= 32 && u32(m, 0) == 0x00010000 {
		h.MaxProfile = MaxProfile{
			MaxZones: u16(m, 14), MaxTwilightPoints: u16(m, 16), MaxStorage: u16(m, 18),
			MaxFunctionDefs: u16(m, 20), MaxInstructionDefs: u16(m, 22),
			MaxStackElements: u16(m, 24), MaxSizeOfInstructions: u16(m, 26),
		}
	}
	return h
}

// GlyphDescription returns glyph g's points, contours, phantom points and
// instructions. It fails with an error wrapping [ErrUnsupportedFormat] for a
// face whose outlines are not TrueType, [ErrGlyphID] for a glyph the font
// does not have, and [ErrInvalidFont] for damaged glyph data. A glyph with no
// outline (a space) has no points and no instructions, and its phantom
// points still follow its advance.
func (f *Face) GlyphDescription(g GlyphID) (*GlyphDescription, error) {
	return f.glyphDescription(g, nil)
}

// GlyphDescription is [Face.GlyphDescription] at the instance: the points
// are those gvar moved to the instance's design, and the phantom points use
// the instance's advance and side bearing. The instructions are the font's
// (cvar and the hinting of variable fonts are the caller's to apply).
func (in *Instance) GlyphDescription(g GlyphID) (*GlyphDescription, error) {
	if in == nil {
		return nil, fmt.Errorf("%w: nil instance", ErrInvalidArgument)
	}
	if !in.active {
		return in.face.glyphDescription(g, nil)
	}
	return in.face.glyphDescription(g, in)
}

func (f *Face) glyphDescription(g GlyphID, in *Instance) (*GlyphDescription, error) {
	if f == nil {
		return nil, fmt.Errorf("%w: nil face", ErrInvalidArgument)
	}
	if f.format != OutlineTrueType {
		return nil, unsupported("glyf", "the face has no TrueType outlines")
	}
	if int(g) >= f.numGlyphs {
		return nil, &FontError{Err: ErrGlyphID, Detail: "glyph id out of range"}
	}
	var vc *varCtx
	if in != nil && in.vt.gvar != nil {
		vc = &varCtx{in.vt.gvar, in.coords}
	}
	s := f.getScratch()
	defer f.putScratch(s)
	s.xs, s.ys, s.fl, s.ends, s.stack, s.comp = s.xs[:0], s.ys[:0], s.fl[:0], s.ends[:0], s.stack[:0], s.comp[:0]
	s.ranges, s.wantRanges = s.ranges[:0], true
	err := f.loadGlyf(s, int(g), vc)
	s.wantRanges = false
	if err != nil {
		return nil, err
	}
	d := &GlyphDescription{
		Points: make([]GlyphPoint, len(s.xs)),
		Ends:   append([]int(nil), s.ends...),
	}
	for i := range s.xs {
		d.Points[i] = GlyphPoint{s.xs[i], s.ys[i], s.fl[i]&1 != 0}
	}
	data, err := f.glyphData(int(g))
	if err != nil {
		return nil, err
	}
	var xMin float32
	if len(data) >= 10 {
		xMin = float32(i16(data, 2))
		nc := i16(data, 0)
		if nc >= 0 {
			if n := u16(data, 10+2*nc); have(data, 12+2*nc, n) {
				d.Instructions = data[12+2*nc : 12+2*nc+n : 12+2*nc+n]
			}
		} else if err := fillComponents(d, data, s.ranges); err != nil {
			return nil, err
		}
	}
	var adv, lsb int32
	if in != nil {
		adv, lsb = in.HMetrics(g)
		if len(d.Points) > 0 {
			xMin = d.Points[0].X
			for _, p := range d.Points {
				xMin = min(xMin, p.X)
			}
			xMin = float32(math.Floor(float64(xMin) + 0.5))
		}
	} else {
		adv, lsb = f.HMetrics(g)
	}
	m := f.Metrics()
	origin := xMin - float32(lsb)
	d.Phantom = [4]GlyphPoint{
		{X: origin, OnCurve: true},
		{X: origin + float32(adv), OnCurve: true},
		{Y: float32(m.Ascender), OnCurve: true},
		{Y: float32(m.Descender), OnCurve: true},
	}
	return d, nil
}

// fillComponents reads the component records of the composite glyph in data
// and the instructions that follow them. ranges holds, in order, the first
// point and the end of each component's points after assembly.
func fillComponents(d *GlyphDescription, data []byte, ranges [][2]int) error {
	d.Components = []GlyphComponent{}
	p := 10
	for more := true; more; {
		if !have(data, p, 4) {
			return invalid("glyf", "component record outside the glyph")
		}
		flags, glyph := u16(data, p), u16(data, p+2)
		p += 4
		c := GlyphComponent{Glyph: GlyphID(glyph), Flags: ComponentFlags(flags), XX: 1, YY: 1}
		argc := 2
		if flags&compArgsAreWords != 0 {
			argc = 4
		}
		if !have(data, p, argc) {
			return invalid("glyf", "component arguments outside the glyph")
		}
		switch {
		case argc == 4 && flags&compArgsAreXY != 0:
			c.Arg1, c.Arg2 = int32(i16(data, p)), int32(i16(data, p+2))
		case argc == 4:
			c.Arg1, c.Arg2 = int32(u16(data, p)), int32(u16(data, p+2))
		case flags&compArgsAreXY != 0:
			c.Arg1, c.Arg2 = int32(int8(data[p])), int32(int8(data[p+1]))
		default:
			c.Arg1, c.Arg2 = int32(data[p]), int32(data[p+1])
		}
		p += argc
		f2 := func(off int) float32 { return float32(i16(data, off)) / 16384 }
		var tn int
		switch {
		case flags&compHaveScale != 0:
			tn = 2
		case flags&compHaveXYScale != 0:
			tn = 4
		case flags&compHave2x2 != 0:
			tn = 8
		}
		if !have(data, p, tn) {
			return invalid("glyf", "component transform outside the glyph")
		}
		switch tn {
		case 2:
			c.XX = f2(p)
			c.YY = c.XX
		case 4:
			c.XX, c.YY = f2(p), f2(p+2)
		case 8:
			// Stored as xscale, scale01, scale10, yscale.
			c.XX, c.XY, c.YX, c.YY = f2(p), f2(p+2), f2(p+4), f2(p+6)
		}
		p += tn
		if k := len(d.Components); k < len(ranges) {
			c.FirstPoint, c.NumPoints = ranges[k][0], ranges[k][1]-ranges[k][0]
		}
		d.Components = append(d.Components, c)
		more = flags&compMoreComponents != 0
		if !more && flags&0x0100 != 0 { // WE_HAVE_INSTRUCTIONS
			if n := u16(data, p); have(data, p+2, n) {
				d.Instructions = data[p+2 : p+2+n : p+2+n]
			}
		}
	}
	return nil
}
