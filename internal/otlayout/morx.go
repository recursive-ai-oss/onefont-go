package otlayout

// AAT extended glyph metamorphosis (the morx table), for faces that carry it
// instead of GSUB (Apple Color Emoji forms flags, keycaps, skin tones and
// families this way). The format is Apple's TrueType Reference Manual,
// "The 'morx' table": chains of subtables, each a finite state machine over
// the glyph array, or a plain glyph-to-glyph lookup.
//
// Every offset and index is checked. A subtable that does not hold together
// stops where it is; glyphs already changed stay changed. The machine stops
// after a bounded number of transitions, so entries that never advance end.

import "encoding/binary"

// Limits of a morx table and of its machines.
const (
	morxMaxChains    = 16
	morxMaxSubtables = 256
	morxMaxClasses   = 4096
	morxMaxStack     = 64
	morxMaxGlyphs    = 65536
	morxDeleted      = 0xFFFF

	// Work of all the machines of one run, in transitions and glyphs moved:
	// so much per glyph, plus a floor for short runs.
	morxGlyphBudget = 1024
	morxBaseBudget  = 1 << 16
)

// Morx is a parsed morx table. The zero value and nil apply nothing.
type Morx struct {
	data   []byte
	chains []morxChain
}

type morxChain struct {
	flags    uint32 // default sub-feature flags
	features []byte // the chain's feature table: 12 bytes per entry
	subs     []morxSub
}

type morxSub struct {
	kind       uint8
	descending bool   // coverage bit 30: process in reverse order
	logical    bool   // coverage bit 28: the order is the text's, not the layout's
	flags      uint32 // sub-feature flags: the subtable runs when they meet the chain's
	body       []byte // after the 12-byte subtable header
}

// MorxRequest is one feature setting asked for by the caller: an AAT feature
// type and selector, as in the font feature registry.
type MorxRequest struct {
	Type, Selector uint16
}

func mu16(b []byte, o int) int {
	if o < 0 || o+2 > len(b) {
		return 0
	}
	return int(binary.BigEndian.Uint16(b[o:]))
}

func mu32(b []byte, o int) int {
	if o < 0 || o+4 > len(b) {
		return 0
	}
	return int(binary.BigEndian.Uint32(b[o:]))
}

// ParseMorx reads the chains and subtable boundaries of a morx table. It
// returns nil when the table is too damaged to hold a chain. Version 1
// tables (mort) are not read.
func ParseMorx(t []byte) *Morx {
	if len(t) < 8 || mu16(t, 0) < 2 {
		return nil
	}
	nChains := min(mu32(t, 4), morxMaxChains)
	m := &Morx{data: t}
	pos := 8
	nSubs := 0
	for range nChains {
		if pos+16 > len(t) {
			break
		}
		clen, nFeat, nSub := mu32(t, pos+4), mu32(t, pos+8), mu32(t, pos+12)
		if clen < 16 || pos+clen > len(t) {
			break
		}
		ch := morxChain{flags: uint32(mu32(t, pos))}
		sp := pos + 16 + 12*nFeat
		end := pos + clen
		if nFeat > clen/12 || sp > end {
			break
		}
		ch.features = t[pos+16 : sp]
		for range nSub {
			if nSubs >= morxMaxSubtables || sp+12 > end {
				break
			}
			slen, cov := mu32(t, sp), mu32(t, sp+4)
			if slen < 12 || sp+slen > end {
				break
			}
			nSubs++
			// Subtables for vertical text only do not apply to horizontal runs,
			// unless bit 29 says they serve both.
			if cov&0x80000000 == 0 || cov&0x20000000 != 0 {
				ch.subs = append(ch.subs, morxSub{
					kind:       uint8(cov & 0xFF),
					descending: cov&0x40000000 != 0,
					logical:    cov&0x10000000 != 0,
					flags:      uint32(mu32(t, sp+8)),
					body:       t[sp+12 : sp+slen],
				})
			}
			sp += slen
		}
		m.chains = append(m.chains, ch)
		pos = end
	}
	if len(m.chains) == 0 {
		return nil
	}
	return m
}

// glyphRec is one buffer glyph, for moving glyphs around.
type glyphRec struct {
	id, cluster, mask, props, cp, src uint32
	syl                               uint8
	lig                               uint16
	ligc                              uint8
}

func (b *Buffer) rec(i int) glyphRec {
	return glyphRec{b.ID[i], b.Cluster[i], b.Mask[i], b.Props[i], b.Cp[i], b.Src[i], b.Syllable[i], b.LigID[i], b.LigComp[i]}
}

func (b *Buffer) putRec(i int, r glyphRec) {
	b.ID[i], b.Cluster[i], b.Mask[i], b.Props[i], b.Cp[i], b.Src[i] = r.id, r.cluster, r.mask, r.props, r.cp, r.src
	b.Syllable[i], b.LigID[i], b.LigComp[i] = r.syl, r.lig, r.ligc
}

// chainFlags computes the sub-feature flags of a chain for the requested
// settings, as the manual describes: they start as the chain's defaults and
// each feature table entry that was asked for, in table order, clears its
// disable bits and sets its enable bits.
func (c *morxChain) chainFlags(req []MorxRequest) uint32 {
	flags := c.flags
	if len(req) == 0 {
		return flags
	}
	for o := 0; o+12 <= len(c.features); o += 12 {
		typ, sel := uint16(mu16(c.features, o)), uint16(mu16(c.features, o+2))
		for _, r := range req {
			if r.Type == typ && r.Selector == sel {
				flags = flags&uint32(mu32(c.features, o+8)) | uint32(mu32(c.features, o+4))
				break
			}
		}
	}
	return flags
}

// ApplyMorx runs the table's chains, in order, over the buffer, which must
// be in logical order, then removes the glyphs the table deleted and makes
// the clusters whole again. req lists the feature settings the caller asked
// for; the font's defaults decide the rest.
//
// A subtable processes the glyphs in layout order, which is the reverse of
// the text's order in a right-to-left run, unless its coverage asks for
// logical order; descending subtables then run the other way round.
func (b *Buffer) ApplyMorx(m *Morx, req []MorxRequest) {
	if m == nil || b.Len() == 0 {
		return
	}
	n := b.Len()
	m2 := min(n, morxMaxGlyphs)
	work := b.grant(poolMorx, m2, morxGlyphBudget, morxBaseBudget, morxGlyphBudget*m2+morxBaseBudget)
	granted := work
	b.morxMax = b.lengthLimit(n, morxMaxGlyphs, morxMaxGlyphs)
	for ci := range m.chains {
		ch := &m.chains[ci]
		flags := ch.chainFlags(req)
		for si := range ch.subs {
			s := &ch.subs[si]
			if s.flags&flags == 0 {
				continue
			}
			if b.Len() > morxMaxGlyphs {
				break
			}
			reverse := s.descending != (b.Dir == RTL && !s.logical)
			if reverse {
				b.Reverse()
			}
			switch s.kind {
			case 0, 1, 2, 5:
				if work > 0 {
					b.morxMachine(s, &work)
				}
			case 4:
				b.morxNoncontextual(s)
			}
			if reverse {
				b.Reverse()
			}
		}
	}
	b.morxCompact()
	b.spend(poolMorx, granted, work)
	b.grew(n)
}

// morxCompact drops deleted glyphs.
func (b *Buffer) morxCompact() {
	j := 0
	for i := range b.ID {
		if b.ID[i] == morxDeleted {
			continue
		}
		if i != j {
			b.putRec(j, b.rec(i))
		}
		j++
	}
	b.Glyphs.truncate(j)
}

// lookupValue reads an AAT lookup table (formats 0, 2, 4, 6, 8 and 10) for
// glyph g. t starts at the lookup's format word.
func lookupValue(t []byte, g int) (int, bool) {
	switch mu16(t, 0) {
	case 0:
		if 2+2*g+2 > len(t) {
			return 0, false
		}
		return mu16(t, 2+2*g), true
	case 2, 4, 6:
		f := mu16(t, 0)
		size, n := mu16(t, 2), mu16(t, 4)
		if size < 4 || 12+size*n > len(t) {
			n = max(0, (len(t)-12)/max(size, 1))
		}
		lo, hi := 0, n
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			u := 12 + size*mid
			var first, last int
			if f == 6 {
				first, last = mu16(t, u), mu16(t, u)
			} else {
				last, first = mu16(t, u), mu16(t, u+2)
			}
			switch {
			case g < first:
				hi = mid
			case g > last:
				lo = mid + 1
			default:
				switch f {
				case 2:
					return mu16(t, u+4), true
				case 6:
					return mu16(t, u+2), true
				}
				off := mu16(t, u+4)
				return mu16(t, off+2*(g-first)), off+2*(g-first)+2 <= len(t)
			}
		}
		return 0, false
	case 8:
		first, n := mu16(t, 2), mu16(t, 4)
		if g < first || g >= first+n || 6+2*(g-first)+2 > len(t) {
			return 0, false
		}
		return mu16(t, 6+2*(g-first)), true
	case 10:
		size, first, n := mu16(t, 2), mu16(t, 4), mu16(t, 6)
		if g < first || g >= first+n || size < 1 || size > 4 {
			return 0, false
		}
		o := 8 + size*(g-first)
		if o+size > len(t) {
			return 0, false
		}
		v := 0
		for k := range size {
			v = v<<8 | int(t[o+k])
		}
		return v, true
	}
	return 0, false
}

func (b *Buffer) morxNoncontextual(s *morxSub) {
	for i, g := range b.ID {
		if g == morxDeleted {
			continue
		}
		// A looked-up glyph 0 means no substitution.
		if v, ok := lookupValue(s.body, int(g)); ok && v != 0 && v != morxDeleted {
			b.ID[i] = uint32(v)
		}
	}
}

// stx is the state table every other subtable type is built on.
type stx struct {
	body                         []byte
	nClasses                     int
	classOff, stateOff, entryOff int
}

func readSTX(body []byte) (stx, bool) {
	if len(body) < 16 {
		return stx{}, false
	}
	x := stx{body: body, nClasses: mu32(body, 0), classOff: mu32(body, 4), stateOff: mu32(body, 8), entryOff: mu32(body, 12)}
	if x.nClasses < 4 || x.nClasses > morxMaxClasses || x.classOff >= len(body) || x.stateOff >= len(body) || x.entryOff >= len(body) {
		return stx{}, false
	}
	return x, true
}

func (x *stx) class(g uint32) int {
	if g == morxDeleted {
		return 2
	}
	v, ok := lookupValue(x.body[x.classOff:], int(g))
	if !ok || v >= x.nClasses {
		return 1
	}
	return v
}

// entry returns the entry for a state and class: its new state, flags and
// the offset of its extra data.
func (x *stx) entry(state, class, extra int) (newState, flags, data int, ok bool) {
	p := x.stateOff + 2*(state*x.nClasses+class)
	if p+2 > len(x.body) {
		return 0, 0, 0, false
	}
	idx := mu16(x.body, p)
	o := x.entryOff + idx*(4+extra)
	if o+4+extra > len(x.body) {
		return 0, 0, 0, false
	}
	return mu16(x.body, o), mu16(x.body, o+2), o + 4, true
}

// Machine flags shared by the subtable types.
const (
	mxSetMark     = 0x8000
	mxDontAdvance = 0x4000
	mxLigPerform  = 0x2000
	mxMarkLast    = 0x2000
	mxLigSetComp  = 0x8000
	mxMarkFirst   = 0x8000
	mxNone        = 0xFFFF
)

func (b *Buffer) morxMachine(s *morxSub, work *int) {
	x, ok := readSTX(s.body)
	if !ok {
		return
	}
	extra := 0
	switch s.kind {
	case 1, 5:
		extra = 4
	case 2:
		extra = 2
	}
	var substOff, ligAct, ligComp, ligTab, insAct int
	switch s.kind {
	case 1:
		substOff = mu32(s.body, 16)
	case 2:
		ligAct, ligComp, ligTab = mu32(s.body, 16), mu32(s.body, 20), mu32(s.body, 24)
	case 5:
		insAct = mu32(s.body, 16)
	}
	budget := 16*(b.Len()+1) + 256
	state, i := 0, 0
	mark, first, last := -1, -1, -1
	var stack [morxMaxStack]int
	sp := 0
	for ; budget > 0 && *work > 0; budget-- {
		*work--
		n := b.Len()
		atEnd := i >= n
		class := 0
		if !atEnd {
			class = x.class(b.ID[i])
		}
		ns, flags, d, ok := x.entry(state, class, extra)
		if !ok {
			return
		}
		cur := i
		advance := flags&mxDontAdvance == 0
		switch s.kind {
		case 0:
			if flags&mxMarkFirst != 0 && !atEnd {
				first = cur
			}
			if flags&mxMarkLast != 0 && !atEnd {
				last = cur
			}
			if v := flags & 0xF; v != 0 && first >= 0 && last >= first && last < n {
				// One step moves the whole marked range and the cluster around it.
				cost := last - first + 1
				cost += b.morxRearrange(v, first, last)
				budget -= cost
				*work -= cost
			}
		case 1:
			mi, ci := mu16(s.body, d), mu16(s.body, d+2)
			if mi != mxNone && mark >= 0 && mark < n {
				b.morxSubstitute(s.body, substOff, mi, mark)
			}
			if ci != mxNone && !atEnd {
				b.morxSubstitute(s.body, substOff, ci, cur)
			}
			if flags&mxSetMark != 0 && !atEnd {
				mark = cur
			}
		case 2:
			if flags&mxLigSetComp != 0 && !atEnd {
				if sp == morxMaxStack {
					copy(stack[:], stack[1:])
					sp--
				}
				stack[sp] = cur
				sp++
			}
			if flags&mxLigPerform != 0 {
				sp = b.morxLigature(s.body, ligAct, ligComp, ligTab, mu16(s.body, d), stack[:sp])
			}
			if ns < 2 && flags&mxLigSetComp == 0 {
				sp = 0
			}
		case 5:
			var after int
			before := b.Len()
			cur, after = b.morxInsert(s.body, insAct, flags, mu16(s.body, d), mu16(s.body, d+2), cur, atEnd, &mark)
			i = cur
			if b.Len() > before {
				*work -= (b.Len() - min(cur, b.Len())) / 4 // the glyphs shifted
			}
			if advance && !atEnd {
				i = cur + after // the loop's step moves past the current glyph
			}
		}
		state = ns
		if advance {
			if atEnd {
				break
			}
			i++
		}
	}
}

// morxSubstitute applies substitution table idx to glyph g of the buffer.
func (b *Buffer) morxSubstitute(body []byte, substOff, idx, pos int) {
	if b.ID[pos] == morxDeleted {
		return
	}
	lo := mu32(body, substOff+4*idx)
	if substOff+lo >= len(body) {
		return
	}
	if v, ok := lookupValue(body[substOff+lo:], int(b.ID[pos])); ok && v != 0 {
		b.ID[pos] = uint32(v)
	}
}

// Rearrangement verbs: how many glyphs of the marked run's start (A, B) and
// end (C, D) move, and the new order as a list of groups. Groups name
// A (first), B, x (the middle) and C, D (the last two), see the manual.
var morxVerbs = [16]struct{ nFirst, nLast int }{
	0: {0, 0}, 1: {1, 0}, 2: {0, 1}, 3: {1, 1}, 4: {2, 0}, 5: {2, 0}, 6: {0, 2}, 7: {0, 2},
	8: {1, 2}, 9: {1, 2}, 10: {2, 1}, 11: {2, 1}, 12: {2, 2}, 13: {2, 2}, 14: {2, 2}, 15: {2, 2},
}

// morxRearrange applies verb to glyphs first..last (inclusive) and merges the
// clusters of the run.
func (b *Buffer) morxRearrange(verb, first, last int) (walked int) {
	v := morxVerbs[verb]
	m := last - first + 1
	if m < v.nFirst+v.nLast {
		return 0
	}
	// The range is copied aside and rebuilt, in memory kept for the next step.
	if cap(b.moved) < 2*m {
		b.moved = make([]glyphRec, 2*max(m, 64))
	}
	run := b.moved[:m]
	for k := range m {
		run[k] = b.rec(first + k)
	}
	// Pieces of the run: A = first nFirst glyphs, x = the middle, D = last nLast glyphs.
	nf, nl := v.nFirst, v.nLast
	a, x, d := run[:nf], run[nf:m-nl], run[m-nl:]
	out := b.moved[m:m]
	// The ends are at most two glyphs, so reversed copies fit in place.
	var ends [4]glyphRec
	rev := func(s []glyphRec, at int) []glyphRec {
		for k := range s {
			ends[at+len(s)-1-k] = s[k]
		}
		return ends[at : at+len(s)]
	}
	switch verb {
	case 1: // Ax -> xA
		out = append(append(out, x...), a...)
	case 2: // xD -> Dx
		out = append(append(out, d...), x...)
	case 3: // AxD -> DxA
		out = append(append(append(out, d...), x...), a...)
	case 4: // ABx -> xAB
		out = append(append(out, x...), a...)
	case 5: // ABx -> xBA
		out = append(append(out, x...), rev(a, 0)...)
	case 6: // xCD -> CDx
		out = append(append(out, d...), x...)
	case 7: // xCD -> DCx
		out = append(append(out, rev(d, 2)...), x...)
	case 8: // AxCD -> CDxA
		out = append(append(append(out, d...), x...), a...)
	case 9: // AxCD -> DCxA
		out = append(append(append(out, rev(d, 2)...), x...), a...)
	case 10: // ABxD -> DxAB
		out = append(append(append(out, d...), x...), a...)
	case 11: // ABxD -> DxBA
		out = append(append(append(out, d...), x...), rev(a, 0)...)
	case 12: // ABxCD -> CDxAB
		out = append(append(append(out, d...), x...), a...)
	case 13: // ABxCD -> CDxBA
		out = append(append(append(out, d...), x...), rev(a, 0)...)
	case 14: // ABxCD -> DCxAB
		out = append(append(append(out, rev(d, 2)...), x...), a...)
	case 15: // ABxCD -> DCxBA
		out = append(append(append(out, rev(d, 2)...), x...), rev(a, 0)...)
	default:
		return 0
	}
	for k, r := range out {
		b.putRec(first+k, r)
	}
	return b.mergeRange(first, last+1)
}

// morxLigature performs the ligature actions starting at action index act
// over the component stack and returns the new stack height (0: it is used up).
func (b *Buffer) morxLigature(body []byte, actOff, compOff, ligOff, act int, stack []int) int {
	total := 0
	minCl := ^uint32(0) // the earliest cluster among the components
	var pending [morxMaxStack]int
	np := 0
	sp := len(stack)
	for steps := 0; sp > 0 && steps < morxMaxStack+1; steps++ {
		sp--
		pos := stack[sp]
		if pos >= b.Len() {
			continue
		}
		minCl = min(minCl, b.Cluster[pos])
		a := uint32(mu32(body, actOff+4*act))
		act++
		last, store := a&0x80000000 != 0, a&0x40000000 != 0
		store = store || last // "last" implies storage
		off := int32(a & 0x3FFFFFFF)
		if off&0x20000000 != 0 {
			off |= ^int32(0x3FFFFFFF)
		}
		comp := int(b.ID[pos]) + int(off)
		if comp < 0 {
			return sp
		}
		total += mu16(body, compOff+2*comp)
		if store {
			lig := mu16(body, ligOff+2*total)
			b.ID[pos] = uint32(lig)
			b.Cluster[pos] = minCl
			for _, p := range pending[:np] {
				b.ID[p] = morxDeleted
			}
			np = 0
		} else if np < len(pending) {
			pending[np] = pos
			np++
		}
		if last {
			break
		}
	}
	return sp
}

// morxInsert performs an insertion entry. It returns the index the current
// glyph has afterwards and how many glyphs were inserted after it (which the
// machine does not visit again).
func (b *Buffer) morxInsert(body []byte, actOff, flags, curIdx, markIdx, cur int, atEnd bool, mark *int) (int, int) {
	nc, nm := flags>>5&0x1F, flags&0x1F
	curBefore, markBefore := flags&0x0800 != 0, flags&0x0400 != 0
	after := 0
	if curIdx != mxNone && nc > 0 && !atEnd && cur < b.Len() && b.Len()+nc <= b.morxMax {
		at := cur
		if !curBefore {
			at = cur + 1
		}
		if b.insertGlyphs(body, actOff, curIdx, nc, at, cur) {
			if *mark >= at {
				*mark += nc
			}
			if curBefore {
				cur += nc
			} else {
				after = nc
			}
		}
	}
	if markIdx != mxNone && nm > 0 && *mark >= 0 && *mark < b.Len() && b.Len()+nm <= b.morxMax {
		at := *mark
		if !markBefore {
			at = *mark + 1
		}
		if b.insertGlyphs(body, actOff, markIdx, nm, at, *mark) {
			if at <= cur {
				cur += nm
			} else if !atEnd {
				// inserted after the current glyph
				after += nm
			}
			if markBefore {
				*mark += nm
			}
		}
	}
	if flags&mxSetMark != 0 && !atEnd {
		*mark = cur
	}
	return cur, after
}

// insertGlyphs inserts count glyphs from the insertion list at index at,
// giving them the cluster of the glyph attach.
func (b *Buffer) insertGlyphs(body []byte, actOff, idx, count, at, attach int) bool {
	if actOff+2*(idx+count) > len(body) {
		return false
	}
	cl, mask, src := b.Cluster[attach], b.Mask[attach], b.Src[attach]
	b.openGap(at, count)
	for k := range count {
		b.ID[at+k] = uint32(mu16(body, actOff+2*(idx+k)))
		b.Cluster[at+k], b.Mask[at+k], b.Src[at+k] = cl, mask, src
	}
	return true
}
