package otlayout

// Limits that keep hostile fonts from costing more than a fixed amount of
// work, however the lookups are arranged.
const (
	maxContext   = 64 // glyphs in one context match
	maxNesting   = 8  // depth of lookups applied from inside lookups
	minGrowth    = 8192
	growthFactor = 4       // a run may grow to this many times its starting length...
	maxExtra     = 1 << 20 // ...but by no more than this many glyphs

	maxGlyphBudget = 2048
	shortRun       = 8 // glyphs of a run that lookups are tried against all at once
)

// growthLimit is the longest a buffer of n glyphs may become. Substitutions
// that would pass it are refused and the buffer is marked Overflow.
func growthLimit(n int) int {
	return max(min(n*growthFactor, n+maxExtra), minGrowth)
}

type ctx struct {
	b       *Buffer
	gdef    *GDEF
	table   *Table
	gsub    bool
	reverse bool // running a reverse chaining pass

	flag, markSet     int
	markBits          *glyphBits // of the mark set, when it is a large one
	mask              uint32
	dig               *digest
	subs              []digest // per-subtable digests of the lookup being run, or nil
	autoZWNJ, autoZWJ bool

	// Variation state (GPOS): normalised coordinates and the contour point
	// lookup. varOn is false at the default design, where no delta applies.
	coords []int16
	varOn  bool
	points ContourPointFunc

	nest   int
	ops    int // remaining work units; every pass stops when it runs out
	maxLen int // largest buffer length a substitution may grow to
}

// workBudget is the number of steps a table may take on n glyphs.
func workBudget(n, lookups int) int {
	return (n+8)*glyphBudget(lookups) + 1<<16
}

// glyphBudget is the work one glyph of a run adds to the budget. It grows with
// the table's lookups up to maxGlyphBudget: a lookup costs a glyph one unit
// when it does not apply, and a font of 500 lookups is a large one, while a
// table can declare 65535.
func glyphBudget(lookups int) int {
	return min(64+4*lookups, maxGlyphBudget)
}

// ApplyGSUB runs the plan's substitution lookups, stage by stage, calling
// each stage's pause function after it. The buffer's masks must be set (see
// Plan.GlobalMask). Glyph properties are initialised from GDEF first.
func (p *Plan) ApplyGSUB(b *Buffer) {
	tp := p.tables[GSUB]
	if tp == nil {
		return
	}
	n := b.Len()
	gb := glyphBudget(tp.table.LookupCount())
	ops := b.grant(poolGSUB, n, gb, 8*gb+1<<16, workBudget(n, tp.table.LookupCount()))
	c := ctx{b: b, gdef: p.gdef, table: tp.table, gsub: true,
		ops: ops, maxLen: b.lengthLimit(n, growthLimit(n))}
	for s := range tp.stages {
		st := &tp.stages[s]
		for li := range st.lookups {
			if c.ops <= 0 {
				break
			}
			c.run(&st.lookups[li])
		}
		if st.pause != nil {
			st.pause(b)
		}
	}
	b.haveOut = false
	b.spend(poolGSUB, ops, c.ops)
	b.grew(n)
}

// ApplyGPOS runs the plan's positioning lookups and then resolves mark and
// cursive attachments. Advances must already be set in the buffer; the
// position slices are created (zeroed) if their length does not match.
func (p *Plan) ApplyGPOS(b *Buffer) {
	if len(b.Ax) != b.Len() || len(b.AttachType) != b.Len() {
		b.PreparePositions()
	}
	tp := p.tables[GPOS]
	if tp != nil {
		n := b.Len()
		gb := glyphBudget(tp.table.LookupCount())
		ops := b.grant(poolGPOS, n, gb, 8*gb+1<<16, workBudget(n, tp.table.LookupCount()))
		c := ctx{b: b, gdef: p.gdef, table: tp.table, coords: p.coords, points: p.points,
			ops: ops, maxLen: growthLimit(n)}
		for _, v := range p.coords {
			c.varOn = c.varOn || v != 0
		}
		if p.zeroMarks == ZeroMarksEarly {
			b.ZeroMarkAdvances()
		}
		for s := range tp.stages {
			st := &tp.stages[s]
			for li := range st.lookups {
				if c.ops <= 0 {
					break
				}
				c.run(&st.lookups[li])
			}
			if st.pause != nil {
				st.pause(b)
			}
		}
		b.spend(poolGPOS, ops, c.ops)
	}
	if p.zeroMarks == ZeroMarksLate {
		b.ZeroMarkAdvances()
	}
	b.ResolveAttachments()
}

func (c *ctx) run(pl *planLookup) {
	// A short run most often holds nothing a lookup can start at. Finding that
	// out here, charged as the pass over the run would be, spares reading the
	// lookup: a text cut into many short runs asks for every lookup of the
	// plan once per run.
	if n := c.b.Len(); n <= shortRun && !pl.dig.maybeAny(c.b.ID) {
		c.ops -= n
		return
	}
	l, ok := c.table.lookup(pl.index)
	if !ok {
		return
	}
	c.mask, c.autoZWNJ, c.autoZWJ, c.dig, c.subs = pl.mask, pl.autoZWNJ, pl.autoZWJ, &pl.dig, pl.subs
	c.flag, c.markSet = l.flag, l.markSet
	c.markBits = c.setBits()
	switch {
	case !c.gsub:
		c.runGPOS(&l)
	case c.table.effectiveType(&l) == 8:
		c.runReverse(&l)
	default:
		c.runForward(&l)
	}
}

func (c *ctx) runForward(l *lookup) {
	b := c.b
	b.idx, b.haveOut = 0, false
	for b.idx < b.Len() {
		if c.ops <= 0 {
			break
		}
		c.ops--
		i := b.idx
		if c.dig.maybe(b.ID[i]) && b.Mask[i]&c.mask != 0 && c.matchProps(b.Props[i], b.ID[i]) {
			p0 := b.pos()
			if c.applySubtables(l) {
				if b.idx == i && b.pos() == p0 {
					b.nextGlyph()
				}
				continue
			}
		}
		b.nextGlyph()
	}
	b.finishPass()
}

func (c *ctx) runReverse(l *lookup) {
	b := c.b
	b.haveOut = false
	c.reverse = true
	for i := b.Len() - 1; i >= 0; i-- {
		if c.ops <= 0 {
			break
		}
		c.ops--
		b.idx = i
		if b.Mask[i]&c.mask != 0 && c.matchProps(b.Props[i], b.ID[i]) {
			c.applySubtables(l)
		}
	}
	c.reverse = false
	b.idx = 0
}

func (c *ctx) runGPOS(l *lookup) {
	b := c.b
	b.idx = 0
	for b.idx < b.Len() {
		if c.ops <= 0 {
			return
		}
		c.ops--
		i := b.idx
		if c.dig.maybe(b.ID[i]) && b.Mask[i]&c.mask != 0 && c.matchProps(b.Props[i], b.ID[i]) && c.applySubtables(l) {
			if b.idx <= i {
				b.idx = i + 1
			}
			continue
		}
		b.idx = i + 1
	}
}

// applySubtables tries the lookup's subtables in order at the current glyph
// and reports whether one applied.
func (c *ctx) applySubtables(l *lookup) bool {
	var gid uint32
	if c.subs != nil {
		gid = c.b.ID[c.b.idx]
	}
	for k := range l.nsub {
		// One glyph can have tens of thousands of subtables, each with its own
		// rules, so the budget is checked between them too.
		if c.ops--; c.ops < 0 {
			break
		}
		// A subtable that cannot start at this glyph is passed over; the step
		// is charged as if it had been tried.
		if c.subs != nil && !c.subs[k].maybe(gid) {
			continue
		}
		typ, st := c.table.subtable(l, k)
		if typ == 0 {
			continue
		}
		var ok bool
		if c.gsub {
			ok = c.applyGSUBSubtable(typ, st)
		} else {
			ok = c.applyGPOSSubtable(typ, st)
		}
		if ok {
			return true
		}
	}
	return false
}

// recurse applies lookup li at the current glyph, for a context lookup's
// sequence lookup records. Nesting depth and the work budget bound it.
func (c *ctx) recurse(li int) {
	if c.nest >= maxNesting || c.ops <= 0 {
		return
	}
	l, ok := c.table.lookup(li)
	if !ok {
		return
	}
	sf, sm, sb, ss := c.flag, c.markSet, c.markBits, c.subs
	c.flag, c.markSet, c.subs = l.flag, l.markSet, nil
	c.markBits = c.setBits()
	c.nest++
	c.applySubtables(&l)
	c.nest--
	c.flag, c.markSet, c.markBits, c.subs = sf, sm, sb, ss
}

// setBits is the markBits of the lookup whose flags are set.
func (c *ctx) setBits() *glyphBits {
	if c.flag&lookupFlagUseMarkSet == 0 || c.gdef == nil {
		return nil
	}
	return c.gdef.markBits(c.markSet)
}

// matchProps applies the lookup flags to one glyph: it reports whether the
// glyph takes part in the lookup (OpenType LookupFlag, GDEF classes).
func (c *ctx) matchProps(p uint32, gid uint32) bool {
	if uint32(c.flag)&p&PropClassMask != 0 {
		return false
	}
	if p&PropMark != 0 {
		// A font with no GDEF table has no mark filtering sets to consult; the
		// reference shaper then processes every mark (or, with a mark
		// attachment type, the marks of that type) as if the set flag were
		// clear.
		if c.flag&lookupFlagUseMarkSet != 0 && c.gdef != nil {
			if c.markBits != nil {
				return c.markBits.has(gid)
			}
			return c.gdef.InMarkSet(c.markSet, gid)
		}
		if m := uint32(c.flag >> 8); m != 0 {
			return m == (p>>propAttachShift)&0xFF
		}
	}
	return true
}

const (
	skipNo uint8 = iota
	skipYes
	skipMaybe
)

// skip decides whether glyph i of g is passed over while matching a
// sequence. context is true for backtrack and lookahead glyphs. Glyphs the
// flags exclude are skipped. Default ignorables are skipped unless they
// match; ZWNJ breaks input sequences, ZWJ never does unless the feature asks.
func (c *ctx) skip(g *Glyphs, i int, context bool) uint8 {
	p := g.Props[i]
	if !c.matchProps(p, g.ID[i]) {
		return skipYes
	}
	if p&PropDefaultIgnorable != 0 {
		ignoreZWNJ := !c.gsub || (context && c.autoZWNJ)
		ignoreZWJ := context || c.autoZWJ
		if (ignoreZWNJ || p&PropZWNJ == 0) && (ignoreZWJ || p&PropZWJ == 0) {
			return skipMaybe
		}
	}
	return skipNo
}

type matchKind uint8

const (
	matchAny matchKind = iota
	matchGlyph
	matchClass
	matchCoverage
)

// matcher tests the k-th element of a context sequence against a glyph.
type matcher struct {
	kind matchKind
	arr  []byte // 16-bit values: glyph IDs, classes, or coverage offsets
	base []byte // coverage offsets are relative to this
	cd   []byte // class definition for matchClass
}

func (m *matcher) match(k int, gid uint32) bool {
	switch m.kind {
	case matchGlyph:
		return uint32(u16(m.arr, 2*k)) == gid
	case matchClass:
		return classOf(m.cd, gid) == u16(m.arr, 2*k)
	case matchCoverage:
		return coverageIndex(sub(m.base, u16(m.arr, 2*k)), gid) >= 0
	}
	return true
}

// next finds the next glyph after i in g that is not skipped and, when m is
// set, matches element k. It returns -1 when there is none.
func (c *ctx) next(g *Glyphs, i int, m *matcher, k int, context bool, syllable uint8) int {
	for {
		i++
		if i >= g.Len() {
			return -1
		}
		if c.ops--; c.ops < 0 {
			return -1
		}
		s := c.skip(g, i, context)
		if s == skipYes {
			continue
		}
		if r, ok := c.test(g, i, m, k, syllable, context); ok {
			if r || s == skipNo {
				return i
			}
		} else if s == skipNo {
			return -1
		}
	}
}

// prev is next walking backwards from i.
func (c *ctx) prev(g *Glyphs, i int, m *matcher, k int, context bool, syllable uint8) int {
	for {
		i--
		if i < 0 {
			return -1
		}
		if c.ops--; c.ops < 0 {
			return -1
		}
		s := c.skip(g, i, context)
		if s == skipYes {
			continue
		}
		if r, ok := c.test(g, i, m, k, syllable, context); ok {
			if r || s == skipNo {
				return i
			}
		} else if s == skipNo {
			return -1
		}
	}
}

// test checks mask, syllable and the pattern for glyph i. ok is false for a
// mismatch. matched is true when a pattern matched and false when there was
// no pattern to test (the glyph is only a candidate).
//
// Backtrack and lookahead glyphs (context) match whatever their mask: the
// mask says which glyphs a feature substitutes, not which it may look at.
func (c *ctx) test(g *Glyphs, i int, m *matcher, k int, syllable uint8, context bool) (matched, ok bool) {
	if !context && (g.Mask[i]&c.mask == 0 || (syllable != 0 && g.Syllable[i] != syllable)) {
		return false, false
	}
	if m == nil {
		return false, true
	}
	if m.match(k, g.ID[i]) {
		return true, true
	}
	return false, false
}

// backStore returns the glyphs that precede the current one and the index to
// walk back from: the output built so far, or the buffer itself when edits
// are in place.
func (c *ctx) backStore() (*Glyphs, int) {
	b := c.b
	if b.haveOut {
		return &b.out, b.out.Len()
	}
	return &b.Glyphs, b.idx
}

// matchInput matches the rest of an input sequence of count glyphs, the
// first being the current glyph. It fills pos with the buffer index of each
// matched glyph and returns the index after the last.
func (c *ctx) matchInput(m *matcher, count int, pos *[maxContext]int) (int, bool) {
	b := c.b
	pos[0] = b.idx
	i := b.idx
	var syl uint8
	if c.gsub {
		syl = b.Syllable[i]
	}
	firstID, firstComp := b.LigID[i], b.markComp(i)
	for k := 1; k < count; k++ {
		j := c.next(&b.Glyphs, i, m, k-1, false, syl)
		if j < 0 {
			return 0, false
		}
		// A glyph attached to a component of an earlier ligature stays with
		// that component: later glyphs must belong to the same one.
		id, comp := b.LigID[j], b.markComp(j)
		if firstID != 0 && firstComp != 0 {
			if firstID != id || firstComp != comp {
				return 0, false
			}
		} else if id != 0 && comp != 0 && id != firstID {
			return 0, false
		}
		pos[k] = j
		i = j
	}
	return i + 1, true
}

// ruleMatch is one context rule ready to match: input, backtrack and
// lookahead sequences and the sequence lookup records to run.
type ruleMatch struct {
	in, bt, la              matcher
	inCount, btCount, laCnt int
	recs                    []byte
	nrec                    int
}

// applyRule matches the rule at the current glyph and, on success, runs its
// sequence lookup records.
func (c *ctx) applyRule(m *ruleMatch) bool {
	b := c.b
	var pos [maxContext]int
	end, ok := c.matchInput(&m.in, m.inCount, &pos)
	if !ok {
		return false
	}
	i := end - 1
	for k := range m.laCnt {
		if i = c.next(&b.Glyphs, i, &m.la, k, true, 0); i < 0 {
			return false
		}
	}
	if m.btCount > 0 {
		g, j := c.backStore()
		for k := range m.btCount {
			if j = c.prev(g, j, &m.bt, k, true, 0); j < 0 {
				return false
			}
		}
	}
	c.applyRecords(m.recs, m.nrec, &pos, m.inCount, end)
	return true
}

// applyRecords runs the sequence lookup records of a matched context. The
// lookups may add or remove glyphs, so matched positions are tracked in the
// buffer's combined order (output so far, then input) and moved by each
// change in length.
func (c *ctx) applyRecords(recs []byte, nrec int, pos *[maxContext]int, count, end int) {
	b := c.b
	var pp [maxContext]int
	base := b.pos() - b.idx
	for j := range count {
		pp[j] = pos[j] + base
	}
	endP := end + base
	for r := range nrec {
		if c.ops--; c.ops < 0 {
			break
		}
		si, li := u16(recs, 4*r), u16(recs, 4*r+2)
		if si >= count {
			continue
		}
		p := pp[si]
		if p < 0 || p >= b.combined() || !c.moveTo(p) {
			continue
		}
		before := b.combined()
		c.recurse(li)
		d := b.combined() - before
		if d == 0 {
			continue
		}
		endP = max(endP+d, p)
		// The run changed length, so the later records' indices must still
		// name the glyphs of the run as it now stands: glyphs the lookup added
		// take the next indices, glyphs it removed give theirs up, and the
		// rest move by the difference.
		next := si + 1
		if d > 0 {
			if d+count > maxContext {
				break
			}
		} else {
			d = max(d, next-count)
			next -= d
		}
		copy(pp[next+d:], pp[next:count])
		next += d
		for j := si + 1; j < next; j++ {
			pp[j] = pp[j-1] + 1
		}
		for ; next < count; next++ {
			pp[next] += d
		}
	}
	c.moveTo(min(endP, b.combined()))
}

// pos is the position of the current glyph in combined order.
func (b *Buffer) pos() int {
	if b.haveOut {
		return b.out.Len()
	}
	return b.idx
}

// combined is the length of the output so far plus the input not yet read.
func (b *Buffer) combined() int {
	if b.haveOut {
		return b.out.Len() + b.Len() - b.idx
	}
	return b.Len()
}

// ensureOut starts building output: everything before the current glyph is
// copied to out so that edits can change the glyph count.
func (b *Buffer) ensureOut() {
	if b.haveOut {
		return
	}
	b.out.truncate(0)
	for i := 0; i < b.idx; i++ {
		b.out.push(&b.Glyphs, i)
	}
	b.haveOut = true
}

// nextGlyph passes the current glyph on unchanged.
func (b *Buffer) nextGlyph() {
	if b.haveOut {
		b.out.push(&b.Glyphs, b.idx)
	}
	b.idx++
}

// finishPass completes a lookup pass: the remaining input is appended to the
// output and the output becomes the buffer.
func (b *Buffer) finishPass() {
	if b.haveOut {
		for ; b.idx < b.Len(); b.idx++ {
			b.out.push(&b.Glyphs, b.idx)
		}
		b.Glyphs.swap(&b.out)
		b.out.truncate(0)
		b.haveOut = false
	}
	b.idx = 0
}

// lastOut returns where the glyph just written by a substitution lives.
func (b *Buffer) lastOut() (*Glyphs, int) {
	if b.haveOut {
		return &b.out, b.out.Len() - 1
	}
	return &b.Glyphs, b.idx - 1
}

// moveTo makes combined position p the current glyph, moving glyphs between
// the output and the input as needed.
func (c *ctx) moveTo(p int) bool {
	b := c.b
	if !c.gsub {
		b.idx = p
		return p >= 0 && p <= b.Len()
	}
	if !b.haveOut {
		if p >= b.idx && p <= b.Len() {
			b.idx = p
			return true
		}
		if p < 0 || p > b.Len() {
			return false
		}
		b.ensureOut()
	}
	n := b.out.Len()
	// Lookup records can send the position back and forth across a long match,
	// so the glyphs moved are work.
	c.ops -= max(n-p, p-n)
	switch {
	case n < p:
		k := p - n
		if b.idx+k > b.Len() {
			return false
		}
		for ; k > 0; k-- {
			b.out.push(&b.Glyphs, b.idx)
			b.idx++
		}
	case n > p:
		k := n - p
		if b.idx < k {
			g := k - b.idx
			c.ops -= b.Len() - b.idx
			b.Glyphs.openGap(b.idx, g)
			b.idx += g
		}
		for j := range k {
			b.Glyphs.set(b.idx-k+j, &b.out, p+j)
		}
		b.idx -= k
		b.out.truncate(p)
	}
	return true
}

// markComp is the ligature component a mark follows; 0 for glyphs that are
// not attached to a ligature component.
func (b *Buffer) markComp(i int) uint8 {
	if b.Props[i]&PropLigated != 0 {
		return 0
	}
	return b.LigComp[i]
}

// numComps is the number of components glyph i stands for.
func (b *Buffer) numComps(i int) int {
	if b.Props[i]&PropLigated != 0 {
		return max(1, int(b.LigComp[i]))
	}
	return 1
}

// setSubstProps refreshes the properties of glyph i of g after it became
// glyph gid: the class comes from GDEF when the font has glyph classes,
// otherwise it is classIfNone when that is set.
func (c *ctx) setSubstProps(g *Glyphs, i int, gid uint32, extra, classIfNone uint32) {
	p := g.Props[i]
	if c.gdef.HasGlyphClasses() {
		p = p&^(PropClassMask|propAttachMask) | c.gdef.classProps(gid)
	} else if classIfNone != 0 {
		p = p&^PropClassMask | classIfNone
	}
	g.Props[i] = p | PropSubstituted | extra
}

// replaceGlyph substitutes the current glyph with gid and moves on.
func (c *ctx) replaceGlyph(gid uint32, extra, classIfNone uint32) {
	b := c.b
	if b.haveOut {
		b.out.push(&b.Glyphs, b.idx)
	}
	b.idx++
	g, i := b.lastOut()
	g.ID[i] = gid
	c.setSubstProps(g, i, gid, extra, classIfNone)
}

func (d *digest) maybeAny(ids []uint32) bool {
	for _, g := range ids {
		if d.maybe(g) {
			return true
		}
	}
	return false
}
