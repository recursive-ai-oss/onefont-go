package otlayout

import (
	"slices"
)

// Feature is one feature setting: a tag and a value. Value 0 turns the
// feature off, 1 on; larger values select alternates (salt=2, aalt=2).
type Feature struct {
	Tag   Tag
	Value uint32
}

// FeatureFlags tune how a feature is added to a plan.
type FeatureFlags uint8

const (
	// FeaturePerGlyph keeps the feature off in the global mask: the shaper
	// turns it on for chosen glyphs by setting bits of Plan.FeatureMask.
	FeaturePerGlyph FeatureFlags = 1 << iota
	// FeatureManualZWNJ stops lookups of this feature from skipping
	// ZWNJ while matching context.
	FeatureManualZWNJ
	// FeatureManualZWJ stops lookups of this feature from skipping ZWJ.
	FeatureManualZWJ
)

// TableKind picks GSUB or GPOS.
type TableKind uint8

// The two layout tables.
const (
	GSUB TableKind = iota
	GPOS
)

// GlobalBit is the mask bit every glyph carries; required features use it.
const GlobalBit uint32 = 1

type featureReq struct {
	tag      Tag
	flags    FeatureFlags
	value    uint32
	maxValue uint32
	ranged   bool // a range of the text sets it, so its lookups run even when the run-wide value is 0
	stage    [2]int
	mask     uint32
	shift    uint8
	skipped  bool
}

// ContourPointFunc returns the position, in font units at the design being
// shaped, of contour point n of glyph gid. ok is false when the glyph has no
// such point. GPOS anchors of format 2 name glyph points this way.
type ContourPointFunc func(gid uint32, n int) (x, y int32, ok bool)

// PlanBuilder collects the features a shaper wants, in order, with pauses
// between stages, and compiles them into a Plan for one font, script and
// language.
type PlanBuilder struct {
	indices int         // lookup indices the plan may still read
	index   map[Tag]int // feature positions, once the list is long

	gsub, gpos *Table
	gdef       *GDEF
	scripts    []Tag
	langs      []Tag
	feats      []featureReq
	pauses     [2][]func(*Buffer)
	coords     []int16
	points     ContourPointFunc
	zeroMarks  ZeroMarks
}

// SetCoords sets the design position the plan is built for: one normalised
// F2DOT14 coordinate per font axis, in fvar order (a variable face's
// Instance.Coords). It selects the FeatureVariations record that applies and
// scales the variation deltas of GPOS device tables. Nil is the default
// design. The slice is copied.
func (pb *PlanBuilder) SetCoords(coords []int16) { pb.coords = append([]int16(nil), coords...) }

// SetContourPoints sets the lookup GPOS anchors of format 2 use to find a
// glyph's contour point. Without it such anchors use their own x and y,
// the design position of the anchor, which is the unhinted result: the
// contour point exists so a hinted outline can move the anchor with its
// grid-fitted point (OpenType, GPOS "Anchor table, format 2"). HarfBuzz,
// which the shared test data follows, also uses the design coordinates; set this only
// when the glyph points of the exact outline being drawn should win.
func (pb *PlanBuilder) SetContourPoints(fn ContourPointFunc) { pb.points = fn }

// ZeroMarks says when a plan zeroes the advance of glyphs GDEF classes as
// marks (or the shaper marked with PropMark).
type ZeroMarks uint8

const (
	// ZeroMarksNone leaves mark advances alone (the shaper may zero them later).
	ZeroMarksNone ZeroMarks = iota
	// ZeroMarksEarly zeroes them before the GPOS lookups run.
	ZeroMarksEarly
	// ZeroMarksLate zeroes them after the lookups and before attachments are
	// resolved. A mark attached to a base then moves back over the advances of
	// the glyphs between them without counting the advance of any mark in
	// between, which is how several marks on one base all land on it.
	ZeroMarksLate
)

// SetZeroMarkAdvances sets when ApplyGPOS zeroes mark advances. The default,
// ZeroMarksNone, leaves it to the caller, who then calls Buffer.ZeroMarkAdvances
// after ApplyGPOS: too late for the attachment of a second mark on one base.
func (pb *PlanBuilder) SetZeroMarkAdvances(z ZeroMarks) { pb.zeroMarks = z }

// NewPlanBuilder starts a plan. gsub, gpos and gdef may be nil. scripts and
// langs are candidate tags in preference order (see ScriptTags, LanguageTags).
func NewPlanBuilder(gsub, gpos *Table, gdef *GDEF, scripts, langs []Tag) *PlanBuilder {
	return &PlanBuilder{gsub: gsub, gpos: gpos, gdef: gdef, scripts: scripts, langs: langs}
}

func (pb *PlanBuilder) find(tag Tag) int {
	// A caller's list of features can be as long as its style sheet.
	if len(pb.feats) > 64 {
		if pb.index == nil {
			pb.index = make(map[Tag]int, len(pb.feats))
		}
		for i := len(pb.index); i < len(pb.feats); i++ {
			pb.index[pb.feats[i].tag] = i
		}
		if i, ok := pb.index[tag]; ok {
			return i
		}
		return -1
	}
	for i := range pb.feats {
		if pb.feats[i].tag == tag {
			return i
		}
	}
	return -1
}

// AddFeature adds a feature with its default value in the current stage of
// both tables. Adding a tag again merges: the new value wins, the earlier
// stage is kept.
func (pb *PlanBuilder) AddFeature(tag Tag, flags FeatureFlags, value uint32) {
	if i := pb.find(tag); i >= 0 {
		f := &pb.feats[i]
		f.flags |= flags
		f.value = value
		f.maxValue = max(f.maxValue, value)
		return
	}
	pb.feats = append(pb.feats, featureReq{
		tag: tag, flags: flags, value: value, maxValue: max(value, 1),
		stage: [2]int{len(pb.pauses[GSUB]), len(pb.pauses[GPOS])},
	})
}

// EnableFeature adds tag globally on with value 1.
func (pb *PlanBuilder) EnableFeature(tag Tag) { pb.AddFeature(tag, 0, 1) }

// AddDefaultFeatures adds the features a horizontal script without a
// dedicated shaper uses. Required variants (rvrn) form a stage of their own;
// then the direction-specific forms (ltra, ltrm or rtla, rtlm), composition
// and localisation (ccmp, locl), the common ligatures and contextual forms,
// and the positioning features. Lookups inside a stage run in lookup order.
func (pb *PlanBuilder) AddDefaultFeatures(dir Direction) {
	pb.EnableFeature(TagOf("rvrn"))
	pb.AddPause(GSUB, nil)
	if dir == RTL {
		pb.EnableFeature(TagOf("rtla"))
		pb.EnableFeature(TagOf("rtlm"))
	} else {
		pb.EnableFeature(TagOf("ltra"))
		pb.EnableFeature(TagOf("ltrm"))
	}
	for _, t := range [...]string{"ccmp", "locl", "mark", "mkmk", "rlig", "calt", "clig", "curs", "dist", "kern", "liga", "rclt"} {
		pb.EnableFeature(TagOf(t))
	}
}

// AddPause ends the current stage of table. After the stage's lookups have
// run, fn is called with the buffer; it may be nil. A shaper uses pauses to
// reorder glyphs or set masks between groups of features.
func (pb *PlanBuilder) AddPause(table TableKind, fn func(*Buffer)) {
	pb.pauses[table] = append(pb.pauses[table], fn)
}

// Build allocates masks and collects the lookups. User features follow the
// shaper's, replacing the value of a tag already added or adding it globally
// in the last stage.
func (pb *PlanBuilder) Build(user []Feature) *Plan {
	return pb.BuildRanged(user, nil)
}

// BuildRanged is Build with features that apply to ranges of the text. A
// ranged tag gets mask bits wide enough for its largest value; it stays off
// unless the plan already enables it globally, and the caller sets its bits
// on the glyphs of each range through Plan.FeatureMask.
func (pb *PlanBuilder) BuildRanged(user, ranged []Feature) *Plan {
	pb.indices = maxPlanIndices
	for _, f := range ranged {
		if i := pb.find(f.Tag); i >= 0 {
			pb.feats[i].maxValue = max(pb.feats[i].maxValue, f.Value)
			pb.feats[i].ranged = true
			continue
		}
		pb.AddFeature(f.Tag, FeaturePerGlyph, 0)
		pb.feats[len(pb.feats)-1].maxValue = max(f.Value, 1)
		pb.feats[len(pb.feats)-1].ranged = true
	}
	for _, f := range user {
		if i := pb.find(f.Tag); i >= 0 {
			r := &pb.feats[i]
			r.flags &^= FeaturePerGlyph
			r.value = f.Value
			r.maxValue = max(r.maxValue, f.Value)
			continue
		}
		pb.AddFeature(f.Tag, 0, f.Value)
	}
	p := &Plan{gdef: pb.gdef, globalMask: GlobalBit, coords: pb.coords, points: pb.points, zeroMarks: pb.zeroMarks}
	next := uint8(1)
	for i := range pb.feats {
		f := &pb.feats[i]
		bits := uint8(0)
		for v := f.maxValue; v > 0; v >>= 1 {
			bits++
		}
		if int(next)+int(bits) > 32 {
			f.skipped = true
			continue
		}
		f.shift = next
		f.mask = (uint32(1)<<bits - 1) << next
		next += bits
		if f.flags&FeaturePerGlyph == 0 {
			p.globalMask |= min(f.value, f.maxValue) << f.shift
		}
	}
	p.feats = make([]featureReq, len(pb.feats))
	copy(p.feats, pb.feats)
	for k, t := range [2]*Table{pb.gsub, pb.gpos} {
		if t == nil {
			continue
		}
		p.tables[k] = pb.collect(t, TableKind(k))
		for s := range p.tables[k].stages {
			if s < len(pb.pauses[k]) {
				p.tables[k].stages[s].pause = pb.pauses[k][s]
			}
		}
	}
	return p
}

func (pb *PlanBuilder) collect(t *Table, kind TableKind) *tablePlan {
	tp := &tablePlan{table: t, stages: make([]planStage, len(pb.pauses[kind])+1)}
	subst := t.featureSubstitution(pb.coords)
	script, _, ok := t.SelectScript(pb.scripts)
	if !ok {
		return tp
	}
	ls, ok := t.SelectLangSys(script, pb.langs)
	if !ok {
		return tp
	}
	// A feature can list 65535 lookup indices, and several features the same
	// list: where each lookup sits is kept, so an index costs one step.
	type place struct{ stage, i int }
	seen := make(map[place]int) // {stage, lookup index} to position
	planned, subtables := 0, 0
	budget := digestBudget{work: planDigestWork, subs: planSubDigests}
	add := func(stage, fi int, mask uint32, auto [2]bool) {
		feat := t.substituteFeature(subst, fi)
		n := min(u16(feat, 2), pb.indices)
		pb.indices -= n
		for i := range n {
			li := u16(feat, 4+2*i)
			if li >= t.LookupCount() {
				continue
			}
			s := &tp.stages[stage]
			if j, dup := seen[place{stage, li}]; dup {
				s.lookups[j].mask |= mask
				s.lookups[j].autoZWNJ = s.lookups[j].autoZWNJ && auto[0]
				s.lookups[j].autoZWJ = s.lookups[j].autoZWJ && auto[1]
				continue
			}
			if planned >= maxPlanLookups {
				continue
			}
			if l, ok := t.lookup(li); ok {
				if subtables+l.nsub > maxPlanSubtables {
					continue
				}
				subtables += l.nsub
			}
			planned++
			seen[place{stage, li}] = len(s.lookups)
			dig, subs := lookupDigests(t, li, &budget)
			s.lookups = append(s.lookups, planLookup{index: li, mask: mask, autoZWNJ: auto[0], autoZWJ: auto[1], dig: dig, subs: subs})
		}
	}
	if fi, ok := ls.requiredFeature(); ok {
		add(0, fi, GlobalBit, [2]bool{true, true})
	}
	for i := range pb.feats {
		f := &pb.feats[i]
		if f.skipped || (f.flags&FeaturePerGlyph == 0 && f.value == 0 && !f.ranged) {
			continue
		}
		fi, ok := t.findFeature(ls, f.tag)
		if !ok {
			continue
		}
		add(f.stage[kind], fi, f.mask, [2]bool{f.flags&FeatureManualZWNJ == 0, f.flags&FeatureManualZWJ == 0})
	}
	for s := range tp.stages {
		slices.SortFunc(tp.stages[s].lookups, func(a, b planLookup) int { return a.index - b.index })
	}
	return tp
}

// Bounds on what one plan takes from a table. A font of a few hundred lookups
// is a large one; the format allows 65535 of 65535 subtables each, all at the
// same bytes.
const (
	maxPlanLookups   = 8192
	maxPlanIndices   = 1 << 18 // lookup indices read from features, both tables
	maxPlanSubtables = 1 << 18 // subtables listed by one table's planned lookups
	planDigestWork   = 1 << 22 // glyphs and subtables read to build digests
	planSubDigests   = 1 << 14 // per-subtable digests kept
)

type planLookup struct {
	index    int
	mask     uint32
	autoZWNJ bool
	autoZWJ  bool
	dig      digest   // glyphs the lookup can start at, possibly too many
	subs     []digest // the same per subtable, for a lookup of several; else nil
}

type planStage struct {
	lookups []planLookup
	pause   func(*Buffer)
}

type tablePlan struct {
	table  *Table
	stages []planStage
}

// Plan is a compiled feature selection for one font, script and language.
// It is read-only and may be shared by concurrent shaping calls.
type Plan struct {
	gdef       *GDEF
	feats      []featureReq
	globalMask uint32
	tables     [2]*tablePlan
	coords     []int16
	points     ContourPointFunc
	zeroMarks  ZeroMarks
}

// GlobalMask is the mask every glyph starts with: the global bit and the
// bits of every feature that is on for the whole run.
func (p *Plan) GlobalMask() uint32 { return p.globalMask }

// FeatureMask returns the mask bits of a feature and the shift of its
// lowest bit; a glyph's value for the feature is (Mask&mask)>>shift. ok is
// false when the feature was never added or no bits were left for it.
func (p *Plan) FeatureMask(tag Tag) (mask uint32, shift uint, ok bool) {
	for i := range p.feats {
		if p.feats[i].tag == tag && !p.feats[i].skipped {
			return p.feats[i].mask, uint(p.feats[i].shift), true
		}
	}
	return 0, 0, false
}

// HasLookups reports whether the plan found any lookup to run in table.
func (p *Plan) HasLookups(table TableKind) bool {
	tp := p.tables[table]
	if tp == nil {
		return false
	}
	for _, s := range tp.stages {
		if len(s.lookups) > 0 {
			return true
		}
	}
	return false
}

// HasFeature reports whether table, for the given script and language tags,
// lists the feature with at least one lookup. A shaper uses it to decide on
// fallbacks such as legacy kerning.
func HasFeature(t *Table, tag Tag, scripts, langs []Tag) bool {
	if t == nil {
		return false
	}
	script, _, ok := t.SelectScript(scripts)
	if !ok {
		return false
	}
	ls, ok := t.SelectLangSys(script, langs)
	if !ok {
		return false
	}
	fi, ok := t.findFeature(ls, tag)
	return ok && u16(t.feature(fi), 2) > 0
}
