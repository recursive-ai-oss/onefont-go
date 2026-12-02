package onefont

import (
	"math"
	"sync"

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
	Min     float64
	Default float64 // within [Min, Max]
	Max     float64
	Hidden  bool   // fvar axis flag HIDDEN_AXIS: not for direct display to users
	NameID  NameID // name table ID of the axis label
	Name    string // the label, chosen as Face.Name chooses; "" when the font has none
}

// NamedInstance is a design the font names, such as "Bold" (fvar, "InstanceRecord").
type NamedInstance struct {
	Name             string // the subfamily name, chosen as Face.Name chooses
	SubfamilyNameID  NameID
	PostScriptNameID NameID    // 0xFFFF when the record has none
	Coords           []float64 // user-space value per axis, in Axes order
}

// Variation sets one axis of an instance to a user-space value.
type Variation struct {
	Tag   Tag
	Value float64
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
	axes      []Axis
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
		a := Axis{Tag: Tag(u32(t, p)), Min: fixed(t, p+4), Default: fixed(t, p+8), Max: fixed(t, p+12),
			Hidden: u16(t, p+16)&1 != 0, NameID: NameID(u16(t, p+18))}
		// Repair an inconsistent range rather than refuse the font: the default
		// lies within [Min, Max].
		a.Max = math.Max(a.Max, a.Min)
		a.Default = math.Min(math.Max(a.Default, a.Min), a.Max)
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
	copy(out, vt.axes)
	for i := range out {
		out[i].Name = f.Name(out[i].NameID)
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
	for _, r := range vt.instances {
		out = append(out, NamedInstance{Name: f.Name(NameID(r.subfamily)), SubfamilyNameID: NameID(r.subfamily),
			PostScriptNameID: NameID(r.postscript), Coords: append([]float64(nil), r.coords...)})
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

func (vt *varTables) normalize(vars []Variation) []int16 {
	if len(vt.axes) == 0 {
		return nil
	}
	coords := make([]int16, len(vt.axes))
	for a, ax := range vt.axes {
		v, set := ax.Default, false
		for _, w := range vars {
			if w.Tag == ax.Tag && !math.IsNaN(w.Value) {
				v, set = w.Value, true
			}
		}
		if !set {
			continue
		}
		v = math.Min(math.Max(v, ax.Min), ax.Max)
		var n float64
		switch {
		case v < ax.Default:
			n = (v - ax.Default) / (ax.Default - ax.Min)
		case v > ax.Default:
			n = (v - ax.Default) / (ax.Max - ax.Default)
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
	active bool // some coordinate is not 0
}

// Instance returns the face at the design vars name (see Normalize for how
// values are read). A face without fvar gives an instance equal to the face.
// Errors wrap ErrInvalidFont when fvar, avar, gvar, HVAR or MVAR is damaged.
func (f *Face) Instance(vars ...Variation) (*Instance, error) {
	vt, err := f.vars()
	if err != nil {
		return nil, err
	}
	return f.instanceAt(vt, vt.normalize(vars)), nil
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
	return in.face.outline(g, sink, in)
}

// GlyphPath returns glyph g's outline at the instance as a Path.
func (in *Instance) GlyphPath(g GlyphID) (Path, error) {
	var p Path
	err := in.Outline(g, &p)
	return p, err
}

// HMetrics returns the glyph's advance width at the instance, rounded to
// whole font units, and its left side bearing. The advance follows HVAR when
// the font has it and otherwise the gvar phantom points. The bearing is the
// hmtx value changed by HVAR's side bearing mapping when there is one, and
// is the default bearing otherwise.
func (in *Instance) HMetrics(g GlyphID) (advance, lsb int) {
	advance, lsb = in.face.HMetrics(g)
	if !in.active {
		return
	}
	vt := in.vt
	if h := vt.hvar; h != nil {
		outer, inner := 0, int(g)
		if h.hasAdv {
			outer, inner = h.adv.Lookup(int(g))
		}
		advance += roundHalfUp(h.store.Delta(outer, inner, in.coords))
		if h.lsb {
			o, i := h.lsbMap.Lookup(int(g))
			lsb += roundHalfUp(h.store.Delta(o, i, in.coords))
		}
		return
	}
	if vt.gvar != nil && in.face.format == OutlineTrueType {
		advance += roundHalfUp(in.face.gvarAdvanceDelta(int(g), in))
	}
	return
}

// Advance returns the advance width at the instance (see HMetrics).
func (in *Instance) Advance(g GlyphID) int {
	a, _ := in.HMetrics(g)
	return a
}

// mvarDelta returns the rounded MVAR delta for a value tag (OpenType MVAR,
// "Value tags"), or 0 when the font has no record for it.
func (in *Instance) mvarDelta(tag string) int {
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
	m := in.face.Metrics()
	if !in.active || in.vt.mvar == nil {
		return m
	}
	for _, e := range []struct {
		tag string
		dst *int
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
	return m
}

// roundHalfUp rounds to the nearest integer with halves going up (toward
// positive infinity), the rounding the reference output uses for
// interpolated advances and metrics: -41.5 becomes -41.
func roundHalfUp(v float64) int { return int(math.Floor(v + 0.5)) }
