package otlayout

// Plain runs.
//
// Most text is a run of letters, digits and punctuation with no marks and no
// default-ignorable characters. For such a run, with a plan whose lookups are
// single and ligature substitutions and pair positioning, the general engine
// does the same few things at every glyph: it asks each lookup's coverage
// whether the glyph is a start, and almost always the answer is no. Simple
// compiles a plan into what those lookups reduce to, so a run is shaped
// without the per-glyph, per-lookup walk, and it gives the same glyphs,
// clusters, advances and offsets as ApplyGSUB and ApplyGPOS.
//
// The compilation is conservative. A plan is Simple only when every lookup it
// holds is either one of the kinds below or can be shown never to apply to
// the glyphs of a plain run:
//
//   - GSUB single (type 1) and ligature (type 4) lookups that ignore no glyph
//     class, and GPOS pair (type 2) lookups that ignore no glyph class, run as
//     the engine runs them, in the engine's order;
//   - every other lookup must not cover any glyph the run holds or makes (a
//     contextual or mark lookup starts at a glyph its first coverage names;
//     for plain glyphs it names none), which is checked per glyph and
//     remembered;
//   - no glyph of the run, before or after substitution, may be a GDEF mark.
//
// A glyph that fails a check makes Apply report false, and the caller shapes
// the run with the general engine. Plans with pauses, variation coordinates,
// contour-point anchors or a work budget the lookups could exhaust are never
// Simple.

// SimpleHooks gives a Simple what it needs from the face.
type SimpleHooks struct {
	// NumGlyphs is the glyph count of the face; a glyph at or beyond it
	// sends the run to the general engine.
	NumGlyphs int
	// Advance returns the design advance of a glyph.
	Advance func(gid uint32) int32
	// LegacyKern returns the value of the face's kern table for a pair, or
	// is nil when the face's kern table is not applied to this plan.
	LegacyKern func(first, second uint32) int32
}

const (
	maxSimpleLookups = 16 // native lookups per table: one bit each
	// Lookup subtables the plan of a plain run may hold.
	maxSimpleSubtables = 4096
	// Ligatures in the longest sets of the native lookups together.
	maxSimpleEntries = 1024
	simplePageBits   = 8 // glyphs per info page
	simpleMemoBits   = 9 // pair memo size is 1<<simpleMemoBits entries
)

type glyphState uint8

const (
	glyphUnknown glyphState = iota
	glyphPlain
	glyphOther
)

// glyphInfo is what a Simple knows about one glyph.
type glyphInfo struct {
	state glyphState
	gsub  uint16 // bit k: native substitution lookup k can start at the glyph
	gpos  uint16 // bit k: native pair lookup k can start at the glyph
	adv   int32
}

type pairEntry struct {
	key                   uint64 // 1<<63 | first<<32 | second; 0 when empty
	dx1, dy1, ax1         int16
	dx2, dy2, ax2         int16
	found, consumesSecond bool
}

type simpleLookup struct {
	typ  uint8 // 1 single, 4 ligature, 2 pair
	subs [][]byte
	memo []pairEntry // pair lookups only; allocated on first use
}

// Simple is a plan compiled for plain runs. It owns caches that Apply fills,
// so one Simple belongs to one goroutine, unlike the Plan it came from.
type Simple struct {
	gdef  *GDEF
	hooks SimpleHooks
	gsub  []simpleLookup
	gpos  []simpleLookup
	inert [][]byte // first coverages of the lookups that must never apply

	pages  []*[1 << simplePageBits]glyphInfo
	legacy []pairEntry
}

// NewSimple compiles p for plain runs, or returns nil when p has something a
// plain run could not shape exactly like the engine.
func (p *Plan) NewSimple(h SimpleHooks) *Simple {
	if len(p.coords) != 0 || p.points != nil || h.Advance == nil || h.NumGlyphs <= 0 {
		return nil
	}
	sp := &Simple{gdef: p.gdef, hooks: h}
	sp.pages = make([]*[1 << simplePageBits]glyphInfo, (h.NumGlyphs+1<<simplePageBits-1)>>simplePageBits)
	if !sp.compile(p, GSUB) || !sp.compile(p, GPOS) {
		return nil
	}
	return sp
}

func (sp *Simple) compile(p *Plan, kind TableKind) bool {
	tp := p.tables[kind]
	if tp == nil {
		return true
	}
	gpos := kind == GPOS
	cost := 0 // most steps the engine can spend on one glyph
	limit := glyphBudget(tp.table.LookupCount())
	scanned := 0 // subtables read, to bound the time and memory of compiling
	entries := 0 // ligatures one glyph can be tried against
	native := 0
	for s := range tp.stages {
		st := &tp.stages[s]
		if st.pause != nil {
			return false
		}
		for li := range st.lookups {
			pl := &st.lookups[li]
			cost++ // the pass visits the glyph
			if pl.mask&p.globalMask == 0 {
				continue // no glyph of the run takes part in it
			}
			l, ok := tp.table.lookup(pl.index)
			if !ok {
				continue
			}
			scanned += l.nsub
			if cost > limit || scanned > maxSimpleSubtables || len(sp.inert) > maxSimpleSubtables {
				return false
			}
			subs, typ, uniform := lookupSubtables(tp.table, &l)
			if len(subs) == 0 {
				continue
			}
			cost += 1 + l.nsub // each subtable tried, and the pair's next glyph
			// Lookups that skip base or ligature glyphs would need the glyph
			// classes of the run; those are left to the engine.
			isNative := uniform && l.flag&0x6 == 0 && native < maxSimpleLookups
			if gpos {
				isNative = isNative && typ == 2
			} else {
				isNative = isNative && (typ == 1 || typ == 4) && tp.table.effectiveType(&l) == typ
			}
			if !isNative {
				for k := 0; k < l.nsub; k++ {
					t, st := tp.table.subtable(&l, k)
					if t == 0 {
						continue
					}
					if cov := firstCoverage(t, gpos, st); cov != nil {
						sp.inert = append(sp.inert, cov)
					}
				}
				continue
			}
			native++
			if typ == 4 {
				c, set, ok := ligatureCost(subs)
				// The plain run walks a glyph's whole set and has no budget.
				if entries += set; !ok || entries > maxSimpleEntries {
					return false
				}
				cost += c
			}
			sl := simpleLookup{typ: uint8(typ), subs: subs}
			if gpos {
				sp.gpos = append(sp.gpos, sl)
			} else {
				sp.gsub = append(sp.gsub, sl)
			}
		}
	}
	// The engine stops applying lookups when its work budget runs out, which
	// a hostile font can arrange. A plan whose lookups cannot spend the
	// budget on any run is shaped the same either way.
	return cost <= limit && len(sp.inert) <= maxSimpleSubtables
}

// lookupSubtables returns the usable subtables of l (extensions unwrapped)
// and, when they all have one type, that type and true.
func lookupSubtables(t *Table, l *lookup) (subs [][]byte, typ int, uniform bool) {
	uniform = true
	for k := 0; k < l.nsub; k++ {
		ty, st := t.subtable(l, k)
		if ty == 0 {
			continue
		}
		if len(subs) == 0 {
			typ = ty
		} else if ty != typ {
			uniform = false
		}
		subs = append(subs, st)
	}
	return subs, typ, uniform
}

// ligatureCost bounds the work the engine spends matching ligature sets at
// one glyph: a step per component after the first.
func ligatureCost(subs [][]byte) (worst, longest int, ok bool) {
	work := 1 << 16
	for _, st := range subs {
		if u16(st, 0) != 1 {
			continue
		}
		nsets := u16(st, 4)
		for k := 0; k < nsets; k++ {
			set := subAt(st, 6+2*k)
			nl := u16(set, 0)
			longest = max(longest, nl)
			if work -= nl + 1; work < 0 {
				return 0, 0, false
			}
			c := 0
			for j := 0; j < nl; j++ {
				if lig := subAt(set, 2+2*j); lig != nil {
					c += max(0, u16(lig, 2)-1)
				}
			}
			worst = max(worst, c)
		}
	}
	return worst, longest, true
}

// otherGlyph stands for every glyph the face does not have.
var otherGlyph = glyphInfo{state: glyphOther}

// info returns what is known of glyph gid, working it out on first use.
func (sp *Simple) info(gid uint32) *glyphInfo {
	if p := gid >> simplePageBits; int(p) < len(sp.pages) {
		if pg := sp.pages[p]; pg != nil {
			if gi := &pg[gid&(1<<simplePageBits-1)]; gi.state != glyphUnknown {
				return gi
			}
		}
	}
	return sp.infoSlow(gid)
}

func (sp *Simple) infoSlow(gid uint32) *glyphInfo {
	if int(gid) >= sp.hooks.NumGlyphs {
		return &otherGlyph
	}
	pg := sp.pages[gid>>simplePageBits]
	if pg == nil {
		pg = new([1 << simplePageBits]glyphInfo)
		sp.pages[gid>>simplePageBits] = pg
	}
	gi := &pg[gid&(1<<simplePageBits-1)]
	sp.fill(gi, gid)
	return gi
}

func (sp *Simple) fill(gi *glyphInfo, gid uint32) {
	gi.state = glyphOther
	if gid == 0 || sp.gdef.classProps(gid)&PropMark != 0 {
		return
	}
	for _, cov := range sp.inert {
		if coverageIndex(cov, gid) >= 0 {
			return
		}
	}
	for k := range sp.gsub {
		for _, st := range sp.gsub[k].subs {
			if coverageIndex(subAt(st, 2), gid) >= 0 {
				gi.gsub |= 1 << k
				break
			}
		}
	}
	for k := range sp.gpos {
		for _, st := range sp.gpos[k].subs {
			if coverageIndex(subAt(st, 2), gid) >= 0 {
				gi.gpos |= 1 << k
				break
			}
		}
	}
	gi.adv = sp.hooks.Advance(gid)
	gi.state = glyphPlain
}

// Apply shapes a plain run in place. ids and cl hold the glyph and cluster
// of each character; ax, dx and dy are at least as long and receive the
// advances and offsets. It returns the number of glyphs left after
// ligatures, which are the first n of every slice, and ok false when the run
// is not plain for this plan: nothing is then meaningful and the general
// engine must shape the run.
func (sp *Simple) Apply(ids, cl []uint32, ax, dx, dy []int32) (n int, ok bool) {
	n = len(ids)
	var gany, pany uint16
	for i, g := range ids {
		gi := sp.info(g)
		if gi.state != glyphPlain {
			return 0, false
		}
		gany |= gi.gsub
		pany |= gi.gpos
		ax[i] = gi.adv
	}
	if gany != 0 {
		var ok bool
		if n, ok = sp.substitute(ids, cl, gany); !ok {
			return 0, false
		}
		pany = 0
		for i, g := range ids[:n] {
			gi := sp.info(g)
			pany |= gi.gpos
			ax[i] = gi.adv
		}
	}
	clear(dx[:n])
	clear(dy[:n])
	if sp.hooks.LegacyKern != nil {
		sp.applyLegacy(ids[:n], ax, dx)
	}
	for k := 0; pany != 0 && k < len(sp.gpos); k++ {
		if pany&(1<<k) != 0 {
			sp.applyPair(k, ids[:n], ax, dx, dy)
		}
	}
	return n, true
}

// substitute runs the native substitution lookups in plan order.
func (sp *Simple) substitute(ids, cl []uint32, gany uint16) (int, bool) {
	n := len(ids)
	for k := range sp.gsub {
		bit := uint16(1) << k
		if gany&bit == 0 {
			continue
		}
		l := &sp.gsub[k]
		w := 0
		for i := 0; i < n; {
			g := ids[i]
			if sp.info(g).gsub&bit == 0 {
				ids[w], cl[w] = g, cl[i]
				w++
				i++
				continue
			}
			var out uint32
			used := 1
			hit := false
			if l.typ == 1 {
				out, hit = l.single(g)
			} else {
				out, used, hit = l.ligature(ids[i:n])
			}
			if !hit {
				ids[w], cl[w] = g, cl[i]
				w++
				i++
				continue
			}
			gi := sp.info(out)
			if gi.state != glyphPlain {
				return 0, false
			}
			gany |= gi.gsub
			ids[w], cl[w] = out, cl[i]
			w++
			i += used
		}
		n = w
		ids, cl = ids[:n], cl[:n]
	}
	return n, true
}

// single is a GSUB type 1 lookup at glyph g.
func (l *simpleLookup) single(g uint32) (uint32, bool) {
	for _, st := range l.subs {
		ci := coverageIndex(subAt(st, 2), g)
		if ci < 0 {
			continue
		}
		switch u16(st, 0) {
		case 1:
			return uint32(int(g)+i16(st, 4)) & 0xFFFF, true
		case 2:
			if ci < u16(st, 4) {
				return uint32(u16(st, 6+2*ci)), true
			}
		}
	}
	return 0, false
}

// ligature is a GSUB type 4 lookup at the start of ids: the ligature glyph
// and the number of glyphs it replaces.
func (l *simpleLookup) ligature(ids []uint32) (gid uint32, used int, ok bool) {
	g := ids[0]
	for _, st := range l.subs {
		if u16(st, 0) != 1 {
			continue
		}
		ci := coverageIndex(subAt(st, 2), g)
		if ci < 0 || ci >= u16(st, 4) {
			continue
		}
		set := subAt(st, 6+2*ci)
		for k := range u16(set, 0) {
			lig := subAt(set, 2+2*k)
			cnt := u16(lig, 2)
			if lig == nil || cnt < 1 || cnt > maxContext || 4+2*(cnt-1) > len(lig) {
				continue
			}
			if cnt > len(ids) {
				continue
			}
			match := true
			for m := 1; m < cnt; m++ {
				if ids[m] != uint32(u16(lig, 2+2*m)) {
					match = false
					break
				}
			}
			if match {
				return uint32(u16(lig, 0)), cnt, true
			}
		}
	}
	return 0, 0, false
}

func (sp *Simple) applyLegacy(ids []uint32, ax, dx []int32) {
	if sp.legacy == nil {
		sp.legacy = make([]pairEntry, 1<<simpleMemoBits)
	}
	for i := 0; i+1 < len(ids); i++ {
		a, b := ids[i], ids[i+1]
		e := &sp.legacy[pairSlot(a, b)]
		key := pairKey(a, b)
		if e.key != key {
			k := sp.hooks.LegacyKern(a, b)
			*e = pairEntry{key: key, ax1: 0}
			// Stored whole: the value can exceed 16 bits only in a hostile
			// kern table, which a direct computation handles below.
			if int32(int16(k)) != k {
				ax[i], ax[i+1], dx[i+1] = sp.legacyDirect(k, ax[i], ax[i+1], dx[i+1])
				e.key = 0
				continue
			}
			k1 := k >> 1
			k2 := k - k1
			e.ax1, e.ax2, e.dx2 = int16(k1), int16(k2), int16(k2)
			e.found = k != 0
		}
		if e.found {
			ax[i] += int32(e.ax1)
			ax[i+1] += int32(e.ax2)
			dx[i+1] += int32(e.dx2)
		}
	}
}

func (sp *Simple) legacyDirect(k, a0, a1, d1 int32) (int32, int32, int32) {
	if k == 0 {
		return a0, a1, d1
	}
	k1 := k >> 1
	k2 := k - k1
	return a0 + k1, a1 + k2, d1 + k2
}

func pairKey(a, b uint32) uint64 { return 1<<63 | uint64(a)<<32 | uint64(b) }

func pairSlot(a, b uint32) uint32 {
	return (a*0x9E3779B1 ^ b*0x85EBCA6B) >> (32 - simpleMemoBits)
}

// applyPair runs pair lookup k over the glyphs the way the engine's
// positioning pass does: at each glyph whose pair applies, the values are
// added, and when the pair has a value for its second glyph the pass
// continues after that glyph.
func (sp *Simple) applyPair(k int, ids []uint32, ax, dx, dy []int32) {
	l := &sp.gpos[k]
	if l.memo == nil {
		l.memo = make([]pairEntry, 1<<simpleMemoBits)
	}
	bit := uint16(1) << k
	n := len(ids)
	for i := 0; i+1 < n; {
		first := ids[i]
		if sp.info(first).gpos&bit == 0 {
			i++
			continue
		}
		second := ids[i+1]
		e := &l.memo[pairSlot(first, second)]
		if key := pairKey(first, second); e.key != key {
			*e = l.pair(first, second)
			e.key = key
		}
		if !e.found {
			i++
			continue
		}
		dx[i] += int32(e.dx1)
		dy[i] += int32(e.dy1)
		ax[i] += int32(e.ax1)
		dx[i+1] += int32(e.dx2)
		dy[i+1] += int32(e.dy2)
		ax[i+1] += int32(e.ax2)
		if e.consumesSecond {
			i += 2
		} else {
			i++
		}
	}
}

// pair evaluates a GPOS type 2 lookup for the pair (first, second): the
// first subtable that has the pair decides.
func (l *simpleLookup) pair(first, second uint32) pairEntry {
	for _, st := range l.subs {
		ci := coverageIndex(subAt(st, 2), first)
		if ci < 0 {
			continue
		}
		vf1, vf2 := u16(st, 4), u16(st, 6)
		s1, s2 := valueSize(vf1), valueSize(vf2)
		var rec []byte
		switch u16(st, 0) {
		case 1:
			if ci >= u16(st, 8) {
				continue
			}
			set := subAt(st, 10+2*ci)
			n := u16(set, 0)
			size := 2 + s1 + s2
			if 2+n*size > len(set) {
				n = max(0, (len(set)-2)/size)
			}
			lo, hi := 0, n
			for lo < hi {
				m := int(uint(lo+hi) >> 1)
				g := uint32(u16(set, 2+m*size))
				switch {
				case second < g:
					hi = m
				case second > g:
					lo = m + 1
				default:
					rec = sub(set, 2+m*size+2)
					lo = hi
				}
			}
		case 2:
			c1, c2 := u16(st, 12), u16(st, 14)
			k1 := classOf(subAt(st, 8), first)
			k2 := classOf(subAt(st, 10), second)
			if k1 >= c1 || k2 >= c2 {
				continue
			}
			off := 16 + (k1*c2+k2)*(s1+s2)
			if off+s1+s2 > len(st) {
				continue
			}
			rec = sub(st, off)
		}
		if rec == nil {
			continue
		}
		var e pairEntry
		e.found = true
		e.consumesSecond = vf2 != 0
		dx, dy, ax := readValue(rec, vf1)
		e.dx1, e.dy1, e.ax1 = int16(dx), int16(dy), int16(ax)
		dx, dy, ax = readValue(sub(rec, s1), vf2)
		e.dx2, e.dy2, e.ax2 = int16(dx), int16(dy), int16(ax)
		return e
	}
	return pairEntry{}
}

// readValue reads the placement and advance fields of a ValueRecord: the
// ones applyValue adds without variation deltas.
func readValue(vr []byte, format int) (dx, dy, ax int) {
	o := 0
	for bit := 0; bit < 3; bit++ {
		if format&(1<<bit) != 0 {
			v := i16(vr, o)
			switch bit {
			case 0:
				dx = v
			case 1:
				dy = v
			case 2:
				ax = v
			}
			o += 2
		}
	}
	return
}
