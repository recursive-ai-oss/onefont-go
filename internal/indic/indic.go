// Package indic is the shaper for the Indic scripts of Microsoft's script
// development pages: Devanagari, Bengali, Gurmukhi, Gujarati, Oriya, Tamil,
// Telugu, Kannada, Malayalam and Sinhala.
//
// Shaping goes in the stages those pages describe. Characters are split into
// syllables and dotted circles are put on broken ones (Prepare). The
// characters of each syllable are then put in the order the basic features
// expect, with a per-glyph mask for each basic feature (the initial
// reordering, run once the localised forms are in). Once the basic features
// ran, the glyphs that need a final place are moved there (the final
// reordering), and the presentation forms and positioning follow.
package indic

import (
	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
	"recursiveai.org/go/onefont/internal/ucd"
	"slices"
)

// New returns an Indic shaper.
func New() shaping.Shaper { return &Shaper{} }

var tag = otlayout.TagOf

// Features of the basic shaping stage, in the order they apply, each its own
// stage. Those flagged per-glyph take effect only on glyphs the reordering
// gave their bit.
var basicFeatures = [...]struct {
	tag      otlayout.Tag
	perGlyph bool
}{
	{tag("nukt"), false}, {tag("akhn"), false}, {tag("rphf"), true}, {tag("rkrf"), false},
	{tag("pref"), true}, {tag("blwf"), true}, {tag("abvf"), true}, {tag("half"), true},
	{tag("pstf"), true}, {tag("vatu"), false}, {tag("cjct"), true},
}

// presentation lists the features after the final reordering.
var presentationFeatures = [...]struct {
	tag      otlayout.Tag
	perGlyph bool
}{
	{tag("init"), true}, {tag("pres"), false}, {tag("abvs"), false}, {tag("blws"), false},
	{tag("psts"), false}, {tag("haln"), false},
}

// masks are the plan's feature bits the reordering sets per glyph.
type masks struct {
	rphf, pref, blwf, abvf, half, pstf, cjct, akhn, init uint32
}

// Shaper is the Indic shaper. It keeps per-run scratch and is not safe for
// concurrent use; the engine gives each root shaper its own.
type Shaper struct {
	shaping.Base

	cfg    config
	virama uint32

	plan *otlayout.Plan
	m    masks
	// consonant forms the face has, by glyph: posBaseC when it has none.
	posCache  map[uint32]uint8
	cachePlan *otlayout.Plan
	scratch   otlayout.Buffer
	probe     [3]uint32

	norm     shapeprep.Normalizer
	an       shapeprep.IndicAnalyzer
	runes    []rune
	src      []int32
	cat, pos []uint8
	syl      []uint8
	order    []int32
	tmp      []uint32
	tmp8     []uint8
	tmp16    []uint16
}

// Features adds the Indic feature set: localised forms and composition,
// then the basic shaping features with a stage each, then (after the final
// reordering) the presentation forms and the common features.
func (s *Shaper) Features(pb *otlayout.PlanBuilder, c *shaping.Context) {
	s.cfg = configFor(c.Script)
	has := func(t otlayout.Tag) bool {
		return otlayout.HasFeature(c.GSUB, t, c.ScriptTags, c.LangTags) || otlayout.HasFeature(c.GPOS, t, c.ScriptTags, c.LangTags)
	}
	if s.cfg.virama == 0x0DCA {
		// Sinhala marks lose their advance before attachments are resolved.
		pb.SetZeroMarkAdvances(otlayout.ZeroMarksLate)
	}
	const manual = otlayout.FeatureManualZWJ | otlayout.FeatureManualZWNJ
	add := func(t otlayout.Tag, flags otlayout.FeatureFlags) {
		if has(t) {
			pb.AddFeature(t, flags, 1)
		}
	}
	add(tag("rvrn"), 0)
	pb.AddPause(otlayout.GSUB, nil)
	if c.Dir == otlayout.RTL {
		add(tag("rtla"), 0)
		add(tag("rtlm"), 0)
	} else {
		add(tag("ltra"), 0)
		add(tag("ltrm"), 0)
	}
	add(tag("locl"), 0)
	add(tag("ccmp"), 0)
	pb.AddPause(otlayout.GSUB, s.initialReordering)
	for _, f := range basicFeatures {
		fl := manual
		if f.tag == tag("blwf") {
			// Below-base forms are made through a joiner (Kannada Ra, ZWJ, Ka).
			fl = otlayout.FeatureManualZWNJ
		}
		if f.perGlyph {
			fl |= otlayout.FeaturePerGlyph
		}
		add(f.tag, fl)
		pb.AddPause(otlayout.GSUB, nil)
	}
	pb.AddPause(otlayout.GSUB, s.finalReordering)
	for _, f := range presentationFeatures {
		fl := manual
		if f.perGlyph {
			fl |= otlayout.FeaturePerGlyph
		}
		add(f.tag, fl)
	}
	for _, t := range [...]string{"calt", "clig", "abvm", "blwm", "mark", "mkmk", "rlig", "curs", "dist", "kern", "liga", "rclt"} {
		add(tag(t), 0)
	}
}

// Behavior keeps the advances marks have in the font: spacing vowel signs
// have a width of their own and the script's fonts place marks with GPOS.
// Sinhala is the exception: its marks are zeroed by their glyph class.
func (s *Shaper) Behavior() shaping.Behavior {
	if s.cfg.virama == 0x0DCA {
		return 0
	}
	return shaping.KeepMarkAdvances
}

// Prepare normalises the run, splits it into syllables and puts a dotted
// circle on each broken one. Per character it records the category, the
// reordering class and the syllable number for Setup.
func (s *Shaper) Prepare(c *shaping.Context, t *shaping.Text) {
	s.cfg = configFor(c.Script)
	s.normalize(c, t)
	s.splitInvalidPairs(t)
	cats, _, sylls := s.an.Analyze(t.Runes)
	_ = cats
	n := len(t.Runes)
	s.runes, s.src = s.runes[:0], s.src[:0]
	s.cat, s.pos, s.syl = s.cat[:0], s.pos[:0], s.syl[:0]
	serial := uint8(0)
	for k := 0; k < len(sylls); k++ {
		sy := sylls[k]
		// A dot reph is a character of its own to the analyser; it belongs
		// to the consonant syllable that follows it.
		if t.Runes[sy.Start] == 0x0D4E && sy.End == sy.Start+1 && k+1 < len(sylls) && sylls[k+1].Kind == shapeprep.KindConsonant {
			sylls[k+1].Start = sy.Start
			continue
		}
		kind := sy.Kind
		// Sinhala: signs that follow a letter of another script are shown
		// on their own, with no dotted circle.
		if kind == shapeprep.KindBroken && s.cfg.virama == 0x0DCA && k > 0 && sylls[k-1].Kind == shapeprep.KindNonCluster {
			kind = shapeprep.KindNonCluster
		}
		var syn uint8
		if kind != shapeprep.KindNonCluster {
			serial = serial%254 + 1
			syn = serial
		}
		if kind == shapeprep.KindBroken {
			s.runes = append(s.runes, 0x25CC)
			s.src = append(s.src, t.Src[sy.Start])
			cat, pos := charProps(0x25CC)
			s.cat, s.pos, s.syl = append(s.cat, cat), append(s.pos, pos), append(s.syl, syn)
		}
		for i := sy.Start; i < sy.End; i++ {
			r := t.Runes[i]
			s.runes = append(s.runes, r)
			s.src = append(s.src, t.Src[i])
			cat, pos := charProps(r)
			if syn == 0 {
				cat, pos = 0, 0
			}
			s.cat, s.pos, s.syl = append(s.cat, cat), append(s.pos, pos), append(s.syl, syn)
		}
	}
	_ = n
	t.Runes, s.runes = s.runes, t.Runes
	t.Src, s.src = s.src, t.Src
}

// Setup gives every glyph its category, class and syllable, and prepares the
// masks the reordering stages use.
func (s *Shaper) Setup(c *shaping.Context, plan *otlayout.Plan, b *otlayout.Buffer) {
	s.plan = plan
	s.cfg = configFor(c.Script)
	if s.cachePlan != plan {
		clear(s.posCache)
		s.cachePlan = plan
	}
	s.virama = 0
	if c.Glyph != nil {
		s.virama = c.Glyph(s.cfg.virama)
	}
	// A feature the caller turned off gets no mask, so the reordering treats
	// it as absent (a syllable has no reph when rphf is off).
	mk := func(t string) uint32 {
		for _, f := range c.Features {
			if f.Tag == tag(t) && f.Value == 0 {
				return 0
			}
		}
		m, _, _ := plan.FeatureMask(tag(t))
		return m
	}
	s.m = masks{rphf: mk("rphf"), pref: mk("pref"), blwf: mk("blwf"), abvf: mk("abvf"), half: mk("half"),
		pstf: mk("pstf"), cjct: mk("cjct"), akhn: mk("akhn"), init: mk("init")}
	space := uint32(0)
	if c.Glyph != nil {
		space = c.Glyph(' ')
	}
	for i := range b.ID {
		// A face without a no-break space shows its space (the usual
		// placeholder base for a lone vowel sign).
		if b.ID[i] == 0 && b.Cp[i] == 0xA0 {
			b.ID[i] = space
		}
		if i < len(s.cat) {
			b.Props[i] = withInfo(b.Props[i], s.cat[i], s.pos[i])
			b.Syllable[i] = s.syl[i]
		}
	}
	if c.GSUB == nil {
		// Without substitutions no stage runs, but the glyphs still need
		// their places.
		s.initialReordering(b)
		s.finalReordering(b)
	}
}

// normalize decomposes what the face cannot show whole and recomposes only
// a consonant with its nukta: matras stay split, since the reordering and
// the features expect the parts.
func (s *Shaper) normalize(c *shaping.Context, t *shaping.Text) {
	s.norm = shapeprep.Normalizer{Covers: c.Covers, Mode: shapeprep.NormDecompose}
	if s.src == nil {
		s.src = make([]int32, 0, len(t.Runes))
	}
	var idx []int32
	s.runes, idx = s.norm.Normalize(s.runes[:0], s.src[:0], t.Runes)
	for i, k := range idx {
		idx[i] = t.Src[k]
	}
	// Compose a consonant and nukta into the character the face has.
	out, oi := s.runes[:0], idx[:0]
	for i := 0; i < len(s.runes); i++ {
		r := s.runes[i]
		if i+1 < len(s.runes) {
			if ab, ok := composeNukta(r, s.runes[i+1]); ok && c.Covers(ab) {
				out, oi = append(out, ab), append(oi, idx[i])
				i++
				continue
			}
		}
		out, oi = append(out, r), append(oi, idx[i])
	}
	t.Runes, s.runes = out, t.Runes
	t.Src, s.src = oi, t.Src
}

// composeNukta composes a letter and the character after it into the one
// character Unicode has for the pair, when that is a letter (a consonant with
// its nukta, or an independent vowel written with two parts, such as Tamil
// AU). Dependent vowels stay split: the reordering and the features expect
// the parts. The pair for Bengali YA is an exclusion in Unicode but a letter
// the fonts have, so it is allowed too.
func composeNukta(a, b rune) (rune, bool) {
	if ucd.GeneralCategoryOf(a) == ucd.GC_Mn || ucd.GeneralCategoryOf(a) == ucd.GC_Mc {
		return 0, false
	}
	if a == 0x09AF && b == 0x09BC {
		return 0x09DF, true
	}
	r, ok := shapeprep.ComposePair(a, b)
	if !ok {
		return 0, false
	}
	if c, _ := shapeprep.IndicCategory(r); c == shapeprep.IndicMatra {
		return 0, false
	}
	return r, true
}

// splitInvalidPairs puts a dotted circle before a vowel sign that cannot
// follow the independent vowel (or the letter that takes no signs) before
// it, so the sign starts a broken cluster of its own.
func (s *Shaper) splitInvalidPairs(t *shaping.Text) {
	need := false
	for i := 0; i+1 < len(t.Runes); i++ {
		if badPair(t.Runes[i], t.Runes[i+1]) {
			need = true
			break
		}
	}
	if !need {
		return
	}
	s.runes, s.src = s.runes[:0], s.src[:0]
	for i, r := range t.Runes {
		if i > 0 && badPair(t.Runes[i-1], r) {
			s.runes, s.src = append(s.runes, 0x25CC), append(s.src, t.Src[i])
		}
		s.runes, s.src = append(s.runes, r), append(s.src, t.Src[i])
	}
	t.Runes, s.runes = s.runes, t.Runes
	t.Src, s.src = s.src, t.Src
}

func badPair(base, sign rune) bool {
	if base < 0x900 || base > 0xDFF {
		return false
	}
	if noSignBases[base] {
		if unlistedSigns[sign] {
			return false
		}
		switch c, _ := shapeprep.IndicCategory(sign); c {
		case shapeprep.IndicMatra, shapeprep.IndicHalant:
			return true
		case shapeprep.IndicAnudatta, shapeprep.IndicNukta, shapeprep.IndicModifier, shapeprep.IndicVedic:
			// An avagraha takes these without a dotted circle; the other
			// letters in the table do not.
			return !avagrahaTakesMarks[base]
		}
		return false
	}
	return slices.Contains(vowelPairs[base], sign)
}
