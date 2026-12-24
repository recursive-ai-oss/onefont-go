package onefont

import (
	"fmt"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shaping"
	"recursiveai.org/go/onefont/internal/ucd"
)

// planCacheSize is how many plans a Shaper keeps. A plan costs a walk over
// the font's lookup list. Text that switches between scripts run after run
// must find every one of them again, or a font of many lookups would be read
// once per run; Unicode has fewer scripts than this.
const planCacheSize = 256

type planEntry struct {
	face      *Face
	coords    []int16
	script    ucd.Script
	language  string
	dir       otlayout.Direction
	features  []otlayout.Feature
	ranged    []otlayout.Feature // tags and largest values of the ranged features
	plan      *otlayout.Plan
	ctx       shaping.Context  // everything but the face callbacks
	kernless  bool             // GPOS has no kern feature for this script
	kernOff   bool             // the caller turned kern off
	simple    *otlayout.Simple // plain-run shortcut for the plan, when fastState is fastOK
	fastState uint8
	used      uint64
}

// Shaper is a reusable shaping buffer. Calling [Shaper.Shape] again with the
// same font, script, language and features reuses the lookup plan and the
// buffers, and allocates nothing once they have grown to the text's size.
//
// The zero Shaper is ready to use. A Shaper must not be copied after first
// use, and is not safe for concurrent use; use one per goroutine. The Run it
// fills belongs to the caller.
type Shaper struct {
	buf    otlayout.Buffer
	params shapeParams
	text   shaping.Text

	runes         []rune
	cluster       []uint32 // cluster value (byte offset) per input rune
	offsets       []int    // byte offset per input rune, kept only for WithOrigins
	feats         []otlayout.Feature
	rfeats        []otlayout.Feature // ranged features, one entry per tag
	dropIgnorable bool               // the last run had no space glyph: ignorables are not output
	cuts          []int              // grapheme boundaries, for WithGraphemeClusters

	bidi   Bidi          // scratch of ShapeText
	chain  FallbackChain // scratch of ShapeText and ShapeRuns: the splitting state
	run    Run           // the run those iterators yield, reused between pieces
	pieces []FontRun     // their pieces

	pool otlayout.Pool // budgets of one call that shapes many runs

	shapers [numShaperKinds]shaping.Shaper
	plans   []*planEntry
	tick    uint64

	aat      []otlayout.MorxRequest // scratch: the call's features as AAT settings
	fids     []uint32               // scratch of the plain-run path: glyphs and clusters
	fcl      []uint32
	rcaches  [runeCacheFaces]*runeCache
	noFast   bool // tests: always take the general path
	fastHits int  // runs the plain-run path shaped, for tests

	markPath  Path // scratch of placeMarks
	face      *Face
	inst      *Instance
	glyphFn   func(rune) uint32
	coversFn  func(rune) bool
	advanceFn func(uint32) int32
}

// NewShaper returns a Shaper ready to use.
func NewShaper() *Shaper {
	s := &Shaper{}
	s.init()
	return s
}

// init binds the glyph callbacks to s itself. The zero Shaper calls it on
// first use, so callbacks never belong to a discarded copy.
func (s *Shaper) init() {
	s.glyphFn = s.glyph
	s.advanceFn = s.advance
	s.coversFn = func(r rune) bool { return s.glyph(r) != 0 }
}

func (s *Shaper) glyph(r rune) uint32 { return uint32(s.face.GlyphIndex(r)) }

func (s *Shaper) advance(g uint32) int32 {
	if s.inst != nil {
		return s.inst.Advance(GlyphID(g))
	}
	return s.face.Advance(GlyphID(g))
}

// Shape shapes text with font into dst, replacing what dst held. See [Shape]
// for the rules; the options are those of [WithDirection], [WithScript],
// [WithLanguage] and [WithFeatures].
//
// Nothing a font or text contains makes Shape panic or run unboundedly:
// substitution and positioning keep work, nesting and growth budgets. A
// lookup that would exceed the work or nesting budget stops being applied;
// one that would grow the run past its limit makes Shape return [ErrLimit]
// (see [Shape] for the limits).
func (s *Shaper) Shape(dst *Run, text string, font Font, opts ...ShapeOption) error {
	if s.glyphFn == nil {
		s.init()
	}
	s.params = shapeParams{features: s.params.features[:0]}
	for _, o := range opts {
		o(&s.params)
	}
	s.buf.Pool, s.buf.Wide = nil, 0 // one run has its own budgets
	return s.shapeWithParams(dst, text, font)
}

// shapeWithParams shapes with s.params as set by the caller.
func (s *Shaper) shapeWithParams(dst *Run, text string, font Font) error {
	dst.reset()
	if font == nil {
		return fmt.Errorf("%w: no font", ErrInvalidArgument)
	}
	face, inst := font.shapeFont()
	if face == nil {
		return fmt.Errorf("%w: no font", ErrInvalidArgument)
	}
	if len(text) > maxShapeText {
		return fmt.Errorf("%w: text of %d bytes is longer than %d", ErrLimit, len(text), maxShapeText)
	}
	s.face, s.inst = face, inst
	if s.shapeFast(dst, text) {
		return nil
	}
	dst.reset()
	s.decode(text)
	n := len(s.runes)
	if n == 0 {
		dst.Direction, dst.Script = DirectionLTR, ""
		return nil
	}

	script := s.pickScript()
	dir := s.pickDirection()
	dst.Direction = DirectionLTR
	if dir == otlayout.RTL {
		dst.Direction = DirectionRTL
	}
	dst.Script = script.Code()

	// A right-to-left run of a script that reads left to right (Hebrew
	// points shaped as Latin, say) is shaped the way the script reads: the
	// text is turned around cluster by cluster, shaped as left to right, and
	// the glyphs stay in that order, which is the visual order the caller
	// asked for. Glyphs of one cluster keep their logical order. Lookups
	// that look at neighbours then see them in reading order.
	shapeDir := dir
	reversed := dir == otlayout.RTL && nativeLTR(script)
	if reversed {
		s.reverseClusters()
		shapeDir = otlayout.LTR
	}

	e := s.plan(script, shapeDir)
	sh := s.shaper(s.kindFor(script))
	c := &e.ctx
	c.Glyph, c.Covers, c.Advance = s.glyphFn, s.coversFn, s.advanceFn

	// Step 1: rewrite the characters.
	s.text.Runes = append(s.text.Runes[:0], s.runes...)
	s.text.Src = s.text.Src[:0]
	for i := range n {
		s.text.Src = append(s.text.Src, int32(i))
	}
	sh.Prepare(c, &s.text)
	s.mergeReordered(reversed)

	// Step 2: characters to glyphs.
	b := &s.buf
	b.Reset()
	b.Dir = shapeDir
	s.mapGlyphs(shapeDir == otlayout.RTL, !c.GDEF.HasGlyphClasses())
	b.InitGlyphProps(c.GDEF)
	b.SetMask(e.plan.GlobalMask())
	s.applyRanges(e.plan)
	sh.Setup(c, e.plan, b)

	// Steps 3 to 5: substitution, advances, positioning.
	// A face with morx has no GSUB in its plan, so only one of the two runs.
	if b.Pool != nil {
		b.Pool.AddRun(b.Len())
	}
	e.plan.ApplyGSUB(b)
	morx := s.face.morxTable()
	if morx != nil {
		s.aat = aatRequests(s.aat, s.params.features, s.face.featTable())
		b.ApplyMorx(morx, s.aat)
	}
	if b.Overflow {
		dst.reset()
		return ErrLimit
	}
	b.PreparePositions()
	for i, g := range b.ID {
		b.Ax[i] = s.advance(g)
	}
	beh := sh.Behavior()
	// Without GPOS to place them, a morx face's marks sit where its own
	// advances put them.
	if morx != nil && c.GPOS == nil {
		beh |= shaping.KeepMarkAdvances
	}
	if e.kernless && !e.kernOff && beh&shaping.NoKernFallback == 0 {
		s.legacyKern()
	}
	e.plan.ApplyGPOS(b)
	sh.Finish(c, b)
	s.cleanUp(beh)
	if c.GPOS == nil && fallbackMarkShapers(shaperKindOf(script), script) && beh&shaping.KeepMarkAdvances == 0 {
		s.placeMarks(shapeDir == otlayout.RTL)
	}

	if shapeDir == otlayout.RTL {
		b.Reverse()
	}
	s.output(dst)
	return nil
}

// decode reads text into runes with their cluster values. Invalid bytes
// become U+FFFD, one each.
func (s *Shaper) decode(text string) {
	s.runes, s.cluster, s.offsets = s.runes[:0], s.cluster[:0], s.offsets[:0]
	var prev rune
	ri := 0 // regional indicators in a row before this character
	for off, r := range text {
		cl := uint32(off)
		isRI := r >= 0x1F1E6 && r <= 0x1F1FF
		if !isRI {
			ri = 0
		}
		if n := len(s.runes); n > 0 && (isContinuation(r, prev) || isRI && ri%2 == 1) {
			cl = s.cluster[n-1]
		}
		if isRI {
			ri++
		}
		s.runes = append(s.runes, r)
		s.cluster = append(s.cluster, cl)
		if s.params.origins {
			s.offsets = append(s.offsets, off)
		}
		prev = r
	}
	if s.params.graphemes {
		// One cluster per extended grapheme cluster, conjuncts included
		// (UAX #29 GB9c): every character takes its cluster's first offset.
		s.cuts = s.chain.seg.Graphemes(s.cuts[:0], s.runes)
		for k := 1; k < len(s.cuts); k++ {
			first := s.cluster[s.cuts[k-1]]
			for i := s.cuts[k-1] + 1; i < s.cuts[k]; i++ {
				s.cluster[i] = first
			}
		}
	}
}

// isContinuation reports whether r joins the cluster of the character before
// it (prev) at HarfBuzz's default cluster level: combining marks, the zero
// width joiner, emoji modifiers, tag characters, a pictograph after a
// joiner, and (decided by the caller's pair count) a regional indicator.
func isContinuation(r, prev rune) bool {
	switch {
	case r < 0x300:
		return false
	case r == 0x200D, r >= 0x1F3FB && r <= 0x1F3FF, r >= 0xE0020 && r <= 0xE007F:
		return true
	case prev == 0x200D && ucd.ExtendedPictographic(r):
		return true
	}
	return shaping.IsMark(r)
}

func (s *Shaper) pickScript() ucd.Script {
	if code := s.params.script; code != "" {
		if sc, ok := scriptFromCode(code); ok {
			return sc
		}
	}
	for _, r := range s.runes {
		if sc := ucd.ScriptOf(r); scriptShapable(sc) {
			return sc
		}
	}
	if sc, ok := scriptFromCode(s.params.carried); ok && scriptShapable(sc) {
		return sc
	}
	// Nothing names a script. A character that is Common but is used by
	// Arabic (the tatweel U+0640, the Arabic comma) still belongs with
	// Arabic text, and a run made of it alone, such as a span of tatweels
	// between words, must join: Script_Extensions says so.
	for _, r := range s.runes {
		if ucd.ScriptOf(r) != ucd.Script_Zyyy {
			continue
		}
		for _, sc := range ucd.ScriptExtensionsOf(r) {
			if sc == ucd.Script_Arab {
				return sc
			}
		}
	}
	return ucd.Script_Zyyy
}

// scriptFromCode looks an ISO 15924 code up without regard to case.
func scriptFromCode(code string) (ucd.Script, bool) {
	if len(code) != 4 {
		return 0, false
	}
	var b [4]byte
	for i := range b {
		c := code[i]
		switch {
		case c >= 'a' && c <= 'z' && i > 0:
		case c >= 'A' && c <= 'Z' && i > 0:
			c += 'a' - 'A'
		case c >= 'a' && c <= 'z':
			c -= 'a' - 'A'
		}
		b[i] = c
	}
	return ucd.ScriptFromCode(string(b[:]))
}

func (s *Shaper) pickDirection() otlayout.Direction {
	switch s.params.dir {
	case DirectionLTR:
		return otlayout.LTR
	case DirectionRTL:
		return otlayout.RTL
	}
	for _, r := range s.runes {
		switch ucd.BidiClassOf(r) {
		case ucd.BC_L:
			return otlayout.LTR
		case ucd.BC_R, ucd.BC_AL:
			return otlayout.RTL
		}
	}
	return otlayout.LTR
}

// kindFor returns the shaper that prepares the text of a run of script on
// the current face. The plan of GPOS lookups stays that of the script.
//
// A morx table reorders and combines a script's characters by itself and
// expects them as typed: moving a vowel sign or splitting one before the
// table runs would do the work twice or hide the sequences it looks for. So
// on such a face the scripts whose shapers rewrite the text take the default
// shaper. Arabic keeps its mark reordering and Hebrew its composition.
func (s *Shaper) kindFor(script ucd.Script) shaperKind {
	k := shaperKindOf(script)
	if s.face.morxTable() != nil {
		switch k {
		case kindThaiLao, kindIndic, kindKhmer, kindMyanmar, kindUSE:
			return kindDefault
		}
	}
	return k
}

func (s *Shaper) shaper(k shaperKind) shaping.Shaper {
	if s.shapers[k] == nil {
		s.shapers[k] = shaperConstructor(k)()
	}
	return s.shapers[k]
}

// plan returns the cached plan for the current face, script, language,
// direction and features, building it when there is none.
func (s *Shaper) plan(script ucd.Script, dir otlayout.Direction) *planEntry {
	s.tick++
	s.feats = s.feats[:0]
	for _, f := range s.params.features {
		s.feats = append(s.feats, otlayout.Feature{Tag: otlayout.Tag(f.Tag), Value: f.Value})
	}
	s.rfeats = s.rfeats[:0]
ranges:
	for _, r := range s.params.ranged {
		for i := range s.rfeats {
			if s.rfeats[i].Tag == otlayout.Tag(r.Tag) {
				s.rfeats[i].Value = max(s.rfeats[i].Value, r.Value)
				continue ranges
			}
		}
		s.rfeats = append(s.rfeats, otlayout.Feature{Tag: otlayout.Tag(r.Tag), Value: r.Value})
	}
	var coords []int16
	if s.inst != nil {
		coords = s.inst.coords
	}
	for _, e := range s.plans {
		if e.script == script && e.face == s.face && e.dir == dir && e.language == s.params.language &&
			sameCoords(e.coords, coords) && sameFeatures(e.features, s.feats) && sameFeatures(e.ranged, s.rfeats) {
			e.used = s.tick
			return e
		}
	}
	var e *planEntry
	if len(s.plans) < planCacheSize {
		e = new(planEntry)
		s.plans = append(s.plans, e)
	} else {
		e = s.plans[0]
		for _, o := range s.plans {
			if o.used < e.used {
				e = o
			}
		}
	}
	s.buildPlan(e, script, dir, coords)
	e.used = s.tick
	return e
}

func sameCoords(a, b []int16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameFeatures(a, b []otlayout.Feature) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (s *Shaper) buildPlan(e *planEntry, script ucd.Script, dir otlayout.Direction, coords []int16) {
	// morx takes the place of GSUB: to the plan and the shapers, a face that
	// shapes through it has no substitution table.
	var gsubData []byte
	if s.face.morxTable() == nil {
		gsubData = s.face.Table(TagGSUB)
	}
	gsub, _ := otlayout.ParseTable(gsubData, false)
	gpos, _ := otlayout.ParseTable(s.face.Table(TagGPOS), true)
	gdef := otlayout.ParseGDEF(s.face.Table(TagGDEF))
	*e = planEntry{
		face: s.face, coords: append([]int16(nil), coords...), script: script, dir: dir,
		language: s.params.language, features: append([]otlayout.Feature(nil), s.feats...),
		ranged: append([]otlayout.Feature(nil), s.rfeats...),
	}
	e.ctx = shaping.Context{
		Script: script, Language: s.params.language, Dir: dir,
		ScriptTags: otlayout.ScriptTags(script.Code()), LangTags: otlayout.LanguageTags(s.params.language),
		GSUB: gsub, GPOS: gpos, GDEF: gdef, Features: e.features,
	}
	pb := otlayout.NewPlanBuilder(gsub, gpos, gdef, e.ctx.ScriptTags, e.ctx.LangTags)
	c := e.ctx
	sh := s.shaper(shaperKindOf(script))
	sh.Features(pb, &c)
	// The instance's design position selects FeatureVariations records and
	// scales the deltas of positioning values and anchors.
	pb.SetCoords(coords)
	// Marks lose their advance before attachments are resolved, so several
	// marks on one base all land on it.
	if sh.Behavior()&shaping.KeepMarkAdvances == 0 && (s.face.morxTable() == nil || gpos != nil) {
		pb.SetZeroMarkAdvances(otlayout.ZeroMarksLate)
	}
	e.plan = pb.BuildRanged(e.features, e.ranged)
	e.kernless = !otlayout.HasFeature(gpos, otlayout.TagOf("kern"), e.ctx.ScriptTags, e.ctx.LangTags)
	for _, f := range e.features {
		if f.Tag == otlayout.TagOf("kern") {
			e.kernOff = f.Value == 0
		}
	}
}

// mergeReordered makes one cluster of the characters that preparing the text
// moved past each other: canonical ordering can carry a mark over the mark of
// the cluster before it, which a text turned around for shaping has next to
// it. The clusters rise along the text, or fall when it is turned around.
func (s *Shaper) mergeReordered(falling bool) {
	src := s.text.Src
	n := len(src)
	low := ^uint32(0)
	for k := range n {
		i := n - 1 - k
		if falling {
			i = k
		}
		c := &s.cluster[src[i]]
		low = min(low, *c)
		*c = low
	}
}

// mapGlyphs fills the buffer from the prepared text: mirrored characters for
// right-to-left runs, variation selectors folded into their base, and the
// properties every shaper starts from.
func (s *Shaper) mapGlyphs(rtl bool, guessClasses bool) {
	b := &s.buf
	rs := s.text.Runes
	for i := 0; i < len(rs); i++ {
		r := rs[i]
		look := r
		if rtl {
			if m, ok := ucd.Mirror(r); ok && s.glyph(m) != 0 {
				look = m
			}
		}
		g := s.glyph(look)
		// A sequence the cmap knows is one glyph: the selector is used up and
		// leaves none, not even a hidden one.
		used := false
		if i+1 < len(rs) && isVariationSelector(rs[i+1]) {
			if vg, ok := s.face.GlyphIndexVariation(r, rs[i+1]); ok {
				g, used = uint32(vg), true
			}
		}
		b.Add(r, g, s.cluster[s.text.Src[i]])
		b.Src[len(b.Src)-1] = uint32(s.text.Src[i])
		var p uint32
		switch {
		case r == 0x200C:
			p = otlayout.PropDefaultIgnorable | otlayout.PropZWNJ
		case r == 0x200D:
			p = otlayout.PropDefaultIgnorable | otlayout.PropZWJ
		case shaping.IsDefaultIgnorable(r):
			p = otlayout.PropDefaultIgnorable
		}
		if shaping.IsMark(r) {
			p |= otlayout.PropMark
			if guessClasses {
				// Only a nonspacing mark loses its advance when the face
				// does not say which glyphs are marks.
				if gc := ucd.GeneralCategoryOf(r); gc == ucd.GC_Mc || gc == ucd.GC_Me {
					p |= otlayout.PropSpacingMark
				}
			}
		} else if guessClasses {
			// Without glyph classes in GDEF every other character's glyph is
			// taken for a base, so lookup flags that skip bases see them.
			p |= otlayout.PropBase
		}
		b.Props[len(b.Props)-1] = p
		if used {
			i++
		}
	}
}

func isVariationSelector(r rune) bool {
	return (r >= 0xFE00 && r <= 0xFE0F) || (r >= 0xE0100 && r <= 0xE01EF)
}

// legacyKern applies the face's kern table between neighbouring glyphs. The
// value is split between the first glyph's advance and the second's, which
// also moves the second by its share, so the pair closes up as one.
func (s *Shaper) legacyKern() {
	b := &s.buf
	for i := 0; i+1 < b.Len(); i++ {
		if b.Props[i]&otlayout.PropMark != 0 || b.Props[i+1]&otlayout.PropMark != 0 {
			continue
		}
		k := s.face.LegacyKern(GlyphID(b.ID[i]), GlyphID(b.ID[i+1]))
		if k == 0 {
			continue
		}
		k1 := k >> 1
		k2 := k - k1
		b.Ax[i] += k1
		b.Ax[i+1] += k2
		b.Dx[i+1] += k2
	}
}

// spaceFraction is the width of a Unicode space as a fraction of the em, for
// faces that have a space glyph but not the specific space character.
var spaceFraction = map[rune][2]int32{
	0x2000: {1, 2}, 0x2001: {1, 1}, 0x2002: {1, 2}, 0x2003: {1, 1}, 0x2004: {1, 3},
	0x2005: {1, 4}, 0x2006: {1, 6}, 0x2009: {1, 5}, 0x200A: {1, 8}, 0x3000: {1, 1},
}

// cleanUp does the steps every script shares after positioning: marks take
// no advance, a Unicode space the face lacks becomes its space glyph at the
// right width, and default-ignorable characters become invisible.
func (s *Shaper) cleanUp(beh shaping.Behavior) {
	b := &s.buf
	if beh&shaping.KeepMarkAdvances == 0 {
		b.ZeroMarkAdvances()
	}
	space := s.glyph(' ')
	// Without a space glyph to stand in for them, default-ignorable
	// characters (variation selectors, soft hyphens, joiners) leave no glyph
	// at all.
	s.dropIgnorable = space == 0 && beh&shaping.KeepIgnorables == 0
	upem := int32(s.face.UnitsPerEm())
	for i := range b.ID {
		if b.ID[i] == 0 && space != 0 {
			if w, ok := spaceFraction[rune(b.Cp[i])]; ok {
				b.ID[i], b.Ax[i] = space, upem*w[0]/w[1]
			}
		}
		// A ligature made from a joiner and the characters after it (family
		// sequences in some emoji fonts) is a glyph of its own and stays.
		if b.Props[i]&otlayout.PropDefaultIgnorable != 0 && b.Props[i]&otlayout.PropLigated == 0 && beh&shaping.KeepIgnorables == 0 {
			b.Ax[i], b.Ay[i] = 0, 0
			if space != 0 {
				b.ID[i] = space
			}
		}
	}
}

func (s *Shaper) output(dst *Run) {
	b := &s.buf
	for i := range b.ID {
		if s.dropIgnorable && b.Props[i]&otlayout.PropDefaultIgnorable != 0 && b.Props[i]&otlayout.PropLigated == 0 {
			continue
		}
		dst.Glyphs = append(dst.Glyphs, GlyphID(b.ID[i]))
		dst.Clusters = append(dst.Clusters, int(b.Cluster[i]))
		dst.AdvanceX = append(dst.AdvanceX, b.Ax[i])
		dst.AdvanceY = append(dst.AdvanceY, b.Ay[i])
		dst.OffsetX = append(dst.OffsetX, b.Dx[i])
		dst.OffsetY = append(dst.OffsetY, b.Dy[i])
		if s.params.origins {
			dst.Origins = append(dst.Origins, s.offsets[min(int(b.Src[i]), len(s.offsets)-1)])
		}
	}
}

// nativeLTR reports whether script is one that reads left to right, as
// opposed to a right-to-left script or one with no direction (Common).
func nativeLTR(script ucd.Script) bool {
	if !scriptShapable(script) {
		return false
	}
	switch script {
	case ucd.Script_Arab, ucd.Script_Hebr, ucd.Script_Syrc, ucd.Script_Thaa, ucd.Script_Cprt, ucd.Script_Khar,
		ucd.Script_Phnx, ucd.Script_Nkoo, ucd.Script_Lydi, ucd.Script_Avst, ucd.Script_Armi, ucd.Script_Phli,
		ucd.Script_Prti, ucd.Script_Sarb, ucd.Script_Orkh, ucd.Script_Samr, ucd.Script_Mand, ucd.Script_Merc,
		ucd.Script_Mero, ucd.Script_Mani, ucd.Script_Mend, ucd.Script_Nbat, ucd.Script_Narb, ucd.Script_Palm,
		ucd.Script_Phlp, ucd.Script_Hatr, ucd.Script_Adlm, ucd.Script_Rohg, ucd.Script_Sogo, ucd.Script_Sogd,
		ucd.Script_Elym, ucd.Script_Chrs, ucd.Script_Yezi, ucd.Script_Ougr:
		return false
	}
	return true
}

// reverseClusters turns the decoded text around cluster by cluster: the
// clusters come in reverse order, each keeping its own characters in order.
func (s *Shaper) reverseClusters() {
	n := len(s.runes)
	rev := func(lo, hi int) {
		for i, j := lo, hi-1; i < j; i, j = i+1, j-1 {
			s.runes[i], s.runes[j] = s.runes[j], s.runes[i]
			s.cluster[i], s.cluster[j] = s.cluster[j], s.cluster[i]
			if len(s.offsets) == n {
				s.offsets[i], s.offsets[j] = s.offsets[j], s.offsets[i]
			}
		}
	}
	rev(0, n)
	// The whole turn reversed every cluster's inside too; turn those back.
	for i := 0; i < n; {
		j := i + 1
		for j < n && s.cluster[j] == s.cluster[i] {
			j++
		}
		rev(i, j)
		i = j
	}
}

// applyRanges turns on the ranged features for the glyphs whose cluster lies
// in their range. A glyph's cluster is its first character's byte offset, so
// a ligature or a syllable that starts inside a range is in it whole.
func (s *Shaper) applyRanges(p *otlayout.Plan) {
	if len(s.params.ranged) == 0 {
		return
	}
	b := &s.buf
	for _, r := range s.params.ranged {
		mask, shift, ok := p.FeatureMask(otlayout.Tag(r.Tag))
		if !ok {
			continue
		}
		start, end := r.Start-s.params.rangeBase, r.End-s.params.rangeBase
		v := min(r.Value, mask>>shift) << shift
		for i := range b.Cluster {
			if c := int(b.Cluster[i]); c >= start && c < end {
				b.Mask[i] = b.Mask[i]&^mask | v
			}
		}
	}
}
