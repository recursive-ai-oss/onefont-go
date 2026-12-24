package onefont

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"recursiveai.org/go/onefont/internal/varstore"
)

// maxAxes bounds fvar's axis count. OpenType allows 65535 but no font has
// more than a handful, and every tuple carries one coordinate per axis.
const maxAxes = 64

// Axis is one variation axis of a variable font (OpenType fvar, "Variation
// axis record"). Min, Default and Max are user-space values: the scale the
// font designer chose, such as 100 to 900 for weight.
type Axis struct {
	Tag     Tag
	Min     float32
	Default float32 // within [Min, Max]
	Max     float32
	Hidden  bool   // fvar axis flag HIDDEN_AXIS: not for direct display to users
	NameID  NameID // name table ID of the axis label
	Name    string // the label, chosen as Face.Name chooses; "" when the font has none
}

// NamedInstance is a design the font names, such as "Bold" (fvar, "InstanceRecord").
type NamedInstance struct {
	Name             string // the subfamily name, chosen as Face.Name chooses
	SubfamilyNameID  NameID
	PostScriptNameID NameID    // 0xFFFF when the record has none
	PostScriptName   string    // the PostScript name, chosen as Face.Name chooses; "" when the record has none
	Coords           []float32 // user-space value per axis, in Axes order
}

// Variation sets one axis of an instance to a user-space value.
type Variation struct {
	Tag   Tag
	Value float32
}

// axisRec is an fvar axis record with its values kept in float64, so
// normalisation does not lose the 16.16 fraction the font stores.
type axisRec struct {
	tag           Tag
	min, def, max float64
	hidden        bool
	nameID        NameID
}

type avarPair struct{ from, to float64 }

type hvarTable struct {
	store       *varstore.Store
	adv         varstore.IndexMap
	hasAdv, lsb bool
	lsbMap      varstore.IndexMap
}

type mvarRecord struct {
	tag          Tag
	outer, inner int
}

type mvarTable struct {
	store *varstore.Store
	recs  []mvarRecord
}

type rawInstance struct {
	subfamily, postscript int
	coords                []float64
}

// varTables is everything a Face reads once to create instances.
type varTables struct {
	axes      []axisRec
	instances []rawInstance
	avar      [][]avarPair // per axis; nil when the axis has no map
	gvar      *gvarTable
	hvar      *hvarTable
	mvar      *mvarTable
}

type varState struct {
	once sync.Once
	vt   *varTables
	err  error
}

func (f *Face) vars() (*varTables, error) {
	f.varOnce.once.Do(func() { f.varOnce.vt, f.varOnce.err = f.readVars() })
	return f.varOnce.vt, f.varOnce.err
}

func fixed(b []byte, off int) float64 { return float64(i32(b, off)) / 65536 }

func (f *Face) readVars() (*varTables, error) {
	vt := &varTables{}
	t := f.Table(TagFvar)
	if t == nil {
		return vt, nil
	}
	if len(t) < 16 || u16(t, 0) != 1 {
		return nil, invalid("fvar", "header missing or version is not 1")
	}
	axesOff, n, axisSize, ninst, instSize := u16(t, 4), u16(t, 8), u16(t, 10), u16(t, 12), u16(t, 14)
	if n > maxAxes || axisSize < 20 || !have(t, axesOff, n*axisSize) {
		return nil, invalid("fvar", "axis records outside the table or too many axes")
	}
	for i := range n {
		p := axesOff + i*axisSize
		a := axisRec{tag: Tag(u32(t, p)), min: fixed(t, p+4), def: fixed(t, p+8), max: fixed(t, p+12),
			hidden: u16(t, p+16)&1 != 0, nameID: NameID(u16(t, p+18))}
		// Repair an inconsistent range rather than refuse the font: the default
		// lies within [Min, Max].
		a.max = math.Max(a.max, a.min)
		a.def = math.Min(math.Max(a.def, a.min), a.max)
		vt.axes = append(vt.axes, a)
	}
	instOff := axesOff + n*axisSize
	if instSize < 4+4*n || !have(t, instOff, ninst*instSize) {
		if ninst > 0 {
			return nil, invalid("fvar", "instance records outside the table")
		}
	} else {
		for i := range ninst {
			p := instOff + i*instSize
			ri := rawInstance{subfamily: u16(t, p), postscript: 0xFFFF}
			for a := range n {
				ri.coords = append(ri.coords, fixed(t, p+4+4*a))
			}
			if instSize >= 6+4*n {
				ri.postscript = u16(t, p+4+4*n)
			}
			vt.instances = append(vt.instances, ri)
		}
	}
	if err := vt.readAvar(f.Table(MakeTag("avar")), n); err != nil {
		return nil, err
	}
	if g := f.Table(MakeTag("gvar")); g != nil && f.format == OutlineTrueType {
		gv, err := parseGvar(g, n)
		if err != nil {
			return nil, err
		}
		vt.gvar = gv
	}
	if h := f.Table(MakeTag("HVAR")); h != nil {
		hv, err := parseHvar(h)
		if err != nil {
			return nil, err
		}
		vt.hvar = hv
	}
	if m := f.Table(MakeTag("MVAR")); m != nil {
		mv, err := parseMvar(m)
		if err != nil {
			return nil, err
		}
		vt.mvar = mv
	}
	return vt, nil
}

// readAvar reads the per-axis segment maps of avar version 1 (version 2's
// extra structures are ignored; its segment maps are the same).
func (vt *varTables) readAvar(t []byte, axisCount int) error {
	if t == nil {
		return nil
	}
	if len(t) < 8 || u16(t, 0) < 1 || u16(t, 0) > 2 {
		return invalid("avar", "header missing or unknown version")
	}
	if u16(t, 6) != axisCount {
		return invalid("avar", "axis count differs from fvar")
	}
	vt.avar = make([][]avarPair, axisCount)
	pos := 8
	for a := range axisCount {
		if !have(t, pos, 2) {
			return invalid("avar", "segment map outside the table")
		}
		n := u16(t, pos)
		pos += 2
		if !have(t, pos, 4*n) {
			return invalid("avar", "segment map outside the table")
		}
		for i := range n {
			vt.avar[a] = append(vt.avar[a], avarPair{float64(i16(t, pos+4*i)) / 16384, float64(i16(t, pos+4*i+2)) / 16384})
		}
		pos += 4 * n
	}
	return nil
}

func parseHvar(t []byte) (*hvarTable, error) {
	if len(t) < 20 || u16(t, 0) != 1 {
		return nil, invalid("HVAR", "header missing or major version is not 1")
	}
	off := u32(t, 4)
	if off >= len(t) {
		return nil, invalid("HVAR", "variation store outside the table")
	}
	st, err := varstore.Parse(t[off:])
	if err != nil {
		return nil, invalid("HVAR", "damaged variation store")
	}
	h := &hvarTable{store: st}
	if o := u32(t, 8); o != 0 {
		if o >= len(t) {
			return nil, invalid("HVAR", "advance mapping outside the table")
		}
		if h.adv, err = varstore.ParseIndexMap(t[o:]); err != nil {
			return nil, invalid("HVAR", "damaged advance mapping")
		}
		h.hasAdv = true
	}
	if o := u32(t, 12); o != 0 {
		if o >= len(t) {
			return nil, invalid("HVAR", "side bearing mapping outside the table")
		}
		if h.lsbMap, err = varstore.ParseIndexMap(t[o:]); err != nil {
			return nil, invalid("HVAR", "damaged side bearing mapping")
		}
		h.lsb = true
	}
	return h, nil
}

func parseMvar(t []byte) (*mvarTable, error) {
	if len(t) < 12 || u16(t, 0) != 1 {
		return nil, invalid("MVAR", "header missing or major version is not 1")
	}
	size, n, off := u16(t, 6), u16(t, 8), u16(t, 10)
	m := &mvarTable{}
	if n == 0 {
		return m, nil
	}
	if size < 8 || !have(t, 12, n*size) || off == 0 || off >= len(t) {
		return nil, invalid("MVAR", "value records or variation store outside the table")
	}
	st, err := varstore.Parse(t[off:])
	if err != nil {
		return nil, invalid("MVAR", "damaged variation store")
	}
	m.store = st
	for i := range n {
		p := 12 + i*size
		m.recs = append(m.recs, mvarRecord{Tag(u32(t, p)), u16(t, p+4), u16(t, p+6)})
	}
	return m, nil
}

// IsVariable reports whether the face has an fvar table.
func (f *Face) IsVariable() bool { return f.HasTable(TagFvar) }

// Axes returns the face's variation axes in fvar order, or nil for a font
// without fvar or with a damaged one (Instance reports the damage).
func (f *Face) Axes() []Axis {
	vt, err := f.vars()
	if err != nil || len(vt.axes) == 0 {
		return nil
	}
	out := make([]Axis, len(vt.axes))
	for i, a := range vt.axes {
		out[i] = Axis{Tag: a.tag, Min: float32(a.min), Default: float32(a.def), Max: float32(a.max),
			Hidden: a.hidden, NameID: a.nameID, Name: f.Name(a.nameID)}
	}
	return out
}

// NamedInstances returns the designs the font names, in fvar order.
func (f *Face) NamedInstances() []NamedInstance {
	vt, err := f.vars()
	if err != nil {
		return nil
	}
	var out []NamedInstance
	// Tens of thousands of instances and of name records fit in a small
	// font, so the table is walked once for all of them.
	want := make(map[NameID]bool, len(vt.instances))
	for _, r := range vt.instances {
		want[NameID(r.subfamily)], want[NameID(r.postscript)] = true, true
	}
	names := f.names(want)
	for _, r := range vt.instances {
		ni := NamedInstance{Name: names[NameID(r.subfamily)], SubfamilyNameID: NameID(r.subfamily),
			PostScriptNameID: NameID(r.postscript), Coords: make([]float32, len(r.coords))}
		for i, c := range r.coords {
			ni.Coords[i] = float32(c)
		}
		if r.postscript != 0 && r.postscript != 0xFFFF {
			ni.PostScriptName = names[NameID(r.postscript)]
		}
		out = append(out, ni)
	}
	return out
}

// Normalize converts user-space axis values to normalised coordinates, one
// F2DOT14 value per axis in fvar order. An axis that vars does not name keeps
// its default (0); a tag the font has no axis for is ignored; of repeated tags
// the last wins. The steps are the ones fvar and avar give: clamp to
// [Min, Max], scale to [-1, 1] around the default, map through the avar
// segment map, then round to the nearest 1/16384. A NaN value leaves its axis
// at the default.
//
// A face without fvar returns nil.
func (f *Face) Normalize(vars ...Variation) ([]int16, error) {
	vt, err := f.vars()
	if err != nil {
		return nil, err
	}
	return vt.normalize(vars), nil
}

// userValues returns each axis's user-space value for vars: the default for
// an axis vars does not name, else the named value clamped to the axis's range.
func (vt *varTables) userValues(vars []Variation) []float64 {
	out := make([]float64, len(vt.axes))
	for a, ax := range vt.axes {
		v := ax.def
		for _, w := range vars {
			if w.Tag == ax.tag && !math.IsNaN(float64(w.Value)) {
				v = float64(w.Value)
			}
		}
		out[a] = math.Min(math.Max(v, ax.min), ax.max)
	}
	return out
}

func (vt *varTables) normalize(vars []Variation) []int16 {
	if len(vt.axes) == 0 {
		return nil
	}
	coords := make([]int16, len(vt.axes))
	for a, v := range vt.userValues(vars) {
		ax := vt.axes[a]
		var n float64
		switch {
		case v < ax.def:
			n = (v - ax.def) / (ax.def - ax.min)
		case v > ax.def:
			n = (v - ax.def) / (ax.max - ax.def)
		}
		if a < len(vt.avar) {
			n = avarMap(vt.avar[a], n)
		}
		n = math.Min(math.Max(n, -1), 1)
		coords[a] = int16(math.Round(n * 16384))
	}
	return coords
}

// avarMap moves v along a piecewise-linear segment map (avar, "Segment
// maps"): between the two pairs that surround it, or onto a pair exactly.
// Beyond the first or last pair the value keeps its offset from that pair.
func avarMap(m []avarPair, v float64) float64 {
	if len(m) == 0 {
		return v
	}
	if v <= m[0].from {
		return v - m[0].from + m[0].to
	}
	for i := 1; i < len(m); i++ {
		if v <= m[i].from {
			a, b := m[i-1], m[i]
			if b.from == a.from {
				return b.to
			}
			return a.to + (v-a.from)/(b.from-a.from)*(b.to-a.to)
		}
	}
	last := m[len(m)-1]
	return v - last.from + last.to
}

// Instance is a face at one design: the face plus normalised coordinates. It
// offers the face's outline, advance and metric methods with the variations
// applied. An Instance is immutable and safe for concurrent use.
type Instance struct {
	face   *Face
	vt     *varTables
	coords []int16
	user   []float64 // user-space values the instance was made from; nil when made from coordinates
	active bool      // some coordinate is not 0

	cache   atomic.Pointer[glyphCache] // what shaping worked out per glyph
	metrics atomic.Pointer[Metrics]
}

// Instance returns the face at the design vars name (see Normalize for how
// values are read). A face without fvar gives an instance equal to the face.
// Errors wrap ErrInvalidFont when fvar, avar, gvar, HVAR or MVAR is damaged.
func (f *Face) Instance(vars ...Variation) (*Instance, error) {
	vt, err := f.vars()
	if err != nil {
		return nil, err
	}
	in := f.instanceAt(vt, vt.normalize(vars))
	if len(vt.axes) > 0 {
		in.user = vt.userValues(vars)
	}
	return in, nil
}

// InstanceNamed returns the face at the named instance whose name equals name
// ignoring ASCII case; of several with one name the first in fvar order wins.
// It returns an error wrapping [ErrNotFound] when the font has no instance of
// that name (including a face without fvar). Other errors are those of
// [Face.Instance].
func (f *Face) InstanceNamed(name string) (*Instance, error) {
	vt, err := f.vars()
	if err != nil {
		return nil, err
	}
	for i, ni := range f.NamedInstances() {
		if !equalFoldASCII(ni.Name, name) {
			continue
		}
		vars := make([]Variation, len(vt.axes))
		for a, ax := range vt.axes {
			vars[a] = Variation{Tag: ax.tag, Value: float32(vt.instances[i].coords[a])}
		}
		return f.Instance(vars...)
	}
	return nil, fmt.Errorf("%w: no named instance %q", ErrNotFound, name)
}

// equalFoldASCII compares a and b with the ASCII letters folded; other bytes
// must match exactly.
func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// Variations returns the instance's user-space value for every axis of the
// face, in fvar order: the values the instance was made with after clamping
// to each axis's range, the axis default for an axis the caller did not name.
// An instance made from normalised coordinates ([Face.InstanceAt]) reports the
// user-space values those coordinates stand for, which can differ from the
// ones that produced them by the 1/16384 grid. A face without axes gives nil.
func (in *Instance) Variations() []Variation {
	if len(in.vt.axes) == 0 {
		return nil
	}
	user := in.user
	if user == nil {
		user = in.vt.denormalize(in.coords)
	}
	out := make([]Variation, len(user))
	for a, v := range user {
		out[a] = Variation{Tag: in.vt.axes[a].tag, Value: float32(v)}
	}
	return out
}

// denormalize undoes normalize: it maps coordinates back through the inverse
// of the avar segment map and scales them to the axis's user-space range.
func (vt *varTables) denormalize(coords []int16) []float64 {
	out := make([]float64, len(vt.axes))
	for a, ax := range vt.axes {
		n := float64(coords[a]) / 16384
		if a < len(vt.avar) && len(vt.avar[a]) > 0 {
			inv := make([]avarPair, len(vt.avar[a]))
			for i, p := range vt.avar[a] {
				inv[i] = avarPair{p.to, p.from}
			}
			n = avarMap(inv, n)
		}
		switch {
		case n < 0:
			out[a] = ax.def + n*(ax.def-ax.min)
		case n > 0:
			out[a] = ax.def + n*(ax.max-ax.def)
		default:
			out[a] = ax.def
		}
		out[a] = math.Min(math.Max(out[a], ax.min), ax.max)
	}
	return out
}

// InstanceAt returns the face at normalised coordinates, one F2DOT14 value per
// axis in fvar order; missing trailing values are 0 and extra ones are
// ignored. Values outside [-16384, 16384] are clamped.
func (f *Face) InstanceAt(coords []int16) (*Instance, error) {
	vt, err := f.vars()
	if err != nil {
		return nil, err
	}
	c := make([]int16, len(vt.axes))
	for i := range c {
		if i < len(coords) {
			c[i] = int16(min(max(int(coords[i]), -16384), 16384))
		}
	}
	return f.instanceAt(vt, c), nil
}

func (f *Face) instanceAt(vt *varTables, c []int16) *Instance {
	in := &Instance{face: f, vt: vt, coords: c}
	for _, v := range c {
		if v != 0 {
			in.active = true
		}
	}
	return in
}

// GlyphIndex returns the glyph for r, as [Face.GlyphIndex] does: the cmap does
// not vary.
func (in *Instance) GlyphIndex(r rune) GlyphID { return in.face.GlyphIndex(r) }

// GlyphIndexVariation is [Face.GlyphIndexVariation] of the instance's face.
func (in *Instance) GlyphIndexVariation(r, selector rune) (GlyphID, bool) {
	return in.face.GlyphIndexVariation(r, selector)
}

// NumGlyphs returns the face's glyph count.
func (in *Instance) NumGlyphs() int { return in.face.numGlyphs }

// UnitsPerEm returns the face's em size in font units.
func (in *Instance) UnitsPerEm() int32 { return int32(in.face.upem) }

// Face returns the face the instance varies.
func (in *Instance) Face() *Face { return in.face }

// Coords returns the normalised F2DOT14 coordinates, one per axis, or nil for
// a face without axes. Layout code feeds them to variation indices. The slice
// is the instance's own; do not modify it.
func (in *Instance) Coords() []int16 { return in.coords }

// Outline draws glyph g at the instance. See Face.Outline for errors and
// limits; gvar tuple, point and work limits add ErrInvalidFont failures.
func (in *Instance) Outline(g GlyphID, sink PathSink) error {
	if !in.active {
		return in.face.Outline(g, sink)
	}
	_, err := in.face.outline(g, sink, in)
	return err
}

// GlyphPath returns glyph g's outline at the instance as a Path.
func (in *Instance) GlyphPath(g GlyphID) (Path, error) {
	var p Path
	err := in.Outline(g, &p)
	return p, err
}

// HMetrics returns the glyph's advance width at the instance, rounded to
// whole font units, and its left side bearing. The advance follows HVAR when
// the font has it and otherwise the gvar phantom points. The bearing is, in
// order: the hmtx value changed by HVAR's side bearing mapping when the font
// has one; else, for a TrueType font with gvar, the left edge of the
// instance's outline (the default bearing for a glyph with no outline); else
// the default bearing.
func (in *Instance) HMetrics(g GlyphID) (advance, lsb int32) {
	advance, lsb = in.hmetrics(g)
	if in.active && in.face.format == OutlineTrueType && in.vt.gvar != nil && !(in.vt.hvar != nil && in.vt.hvar.lsb) {
		// Without an HVAR side bearing mapping the bearing is the instance
		// outline's left edge: the left phantom point sits at xMin - lsb and
		// moves with the glyph, so xMin is what the instance's bearing is.
		if _, c, err := in.GlyphBounds(g); err == nil && !c.Empty() {
			lsb = roundHalfUp(float64(c.MinX))
		}
	}
	return
}

// hmetrics is HMetrics without the outline-derived bearing, which costs a
// glyph decode that advance lookups on the shaping path must not pay.
func (in *Instance) hmetrics(g GlyphID) (advance, lsb int32) {
	advance, lsb = in.face.HMetrics(g)
	if !in.active {
		return
	}
	if h := in.vt.hvar; h != nil && h.lsb {
		o, i := h.lsbMap.Lookup(int(g))
		lsb += roundHalfUp(h.store.Delta(o, i, in.coords))
	}
	return advance + in.advanceDelta(g), lsb
}

// advanceDelta is what the design position adds to a glyph's advance, from
// HVAR or, without it, from the phantom points of gvar.
func (in *Instance) advanceDelta(g GlyphID) int32 {
	h, gv := in.vt.hvar, in.vt.gvar
	if h == nil && (gv == nil || in.face.format != OutlineTrueType) {
		return 0
	}
	c := glyphCacheOf(&in.cache)
	if d, ok := c.advance(g); ok {
		return d
	}
	if c.spent.Load() >= maxGlyphWork {
		return 0
	}
	var d int32
	if h != nil {
		outer, inner := 0, int(g)
		if h.hasAdv {
			outer, inner = h.adv.Lookup(int(g))
		}
		d = roundHalfUp(h.store.Delta(outer, inner, in.coords))
		c.spent.Add(int64(h.store.NumRegions(outer)) * int64(h.store.AxisCount()))
	} else {
		v, work := in.face.gvarAdvanceDelta(int(g), in)
		d = roundHalfUp(v)
		c.spent.Add(int64(work))
	}
	c.setAdvance(g, d)
	return d
}

// Advance returns the advance width at the instance (see HMetrics).
func (in *Instance) Advance(g GlyphID) int32 {
	a := in.face.Advance(g)
	if in.active {
		a += in.advanceDelta(g)
	}
	return a
}

// mvarDelta returns the rounded MVAR delta for a value tag (OpenType MVAR,
// "Value tags"), or 0 when the font has no record for it.
func (in *Instance) mvarDelta(tag string) int32 {
	m := in.vt.mvar
	if m == nil {
		return 0
	}
	t := MakeTag(tag)
	for _, r := range m.recs {
		if r.tag == t {
			return roundHalfUp(m.store.Delta(r.outer, r.inner, in.coords))
		}
	}
	return 0
}

// Metrics returns the face's metrics changed by MVAR at the instance. Fields
// MVAR has no record for, and the weight and width classes, are the face's.
func (in *Instance) Metrics() Metrics {
	if !in.active || in.vt.mvar == nil {
		return in.face.Metrics()
	}
	// Sixteen deltas, each as long as the font makes its region list: once.
	if m := in.metrics.Load(); m != nil {
		return *m
	}
	m := in.face.Metrics()
	for _, e := range []struct {
		tag string
		dst *int32
	}{
		{"hasc", &m.Ascender}, {"hdsc", &m.Descender}, {"hlgp", &m.LineGap},
		{"tasc", &m.TypoAscent}, {"tdsc", &m.TypoDescent}, {"tlgp", &m.TypoLineGap},
		{"hcla", &m.WinAscent}, {"hcld", &m.WinDescent},
		{"xhgt", &m.XHeight}, {"cpht", &m.CapHeight},
		{"sbyo", &m.SubscriptYOffset}, {"spyo", &m.SuperscriptYOffset},
		{"stro", &m.StrikeoutPosition}, {"strs", &m.StrikeoutSize},
		{"undo", &m.UnderlinePosition}, {"unds", &m.UnderlineThickness},
	} {
		*e.dst += in.mvarDelta(e.tag)
	}
	keep := m
	in.metrics.Store(&keep)
	return m
}

// roundHalfUp rounds to the nearest integer with halves going up (toward
// positive infinity), the rounding the reference output uses for
// interpolated advances and metrics: -41.5 becomes -41.
func roundHalfUp(v float64) int32 { return int32(math.Floor(v + 0.5)) }
