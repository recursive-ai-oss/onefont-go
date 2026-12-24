package otlayout

// applyContext applies a SequenceContext (lookup types GSUB 5, GPOS 7) or a
// ChainedSequenceContext (GSUB 6, GPOS 8) subtable, formats 1 to 3.
func (c *ctx) applyContext(st []byte, chain bool) bool {
	b := c.b
	gid := b.ID[b.idx]
	var m ruleMatch
	switch u16(st, 0) {
	case 1:
		ci := coverageIndex(subAt(st, 2), gid)
		if ci < 0 || ci >= u16(st, 4) {
			return false
		}
		return c.tryRuleSet(subAt(st, 6+2*ci), &m, chain, matchGlyph, nil, nil, nil)
	case 2:
		if coverageIndex(subAt(st, 2), gid) < 0 {
			return false
		}
		var bt, in, la []byte
		var count, sets int
		if chain {
			bt, in, la = subAt(st, 4), subAt(st, 6), subAt(st, 8)
			count, sets = u16(st, 10), 12
		} else {
			in = subAt(st, 4)
			count, sets = u16(st, 6), 8
		}
		cls := classOf(in, gid)
		if cls >= count {
			return false
		}
		return c.tryRuleSet(subAt(st, sets+2*cls), &m, chain, matchClass, bt, in, la)
	case 3:
		return c.applyContext3(st, chain, &m)
	}
	return false
}

// tryRuleSet tries each rule of a rule set in order.
func (c *ctx) tryRuleSet(set []byte, m *ruleMatch, chain bool, kind matchKind, bt, in, la []byte) bool {
	for r := range u16(set, 0) {
		rule := subAt(set, 2+2*r)
		if c.ops--; c.ops < 0 {
			break
		}
		if rule == nil {
			continue
		}
		if setupRule(m, rule, chain, kind, bt, in, la) && c.applyRule(m) {
			return true
		}
	}
	return false
}

// setupRule reads one rule of formats 1 and 2 into m, checking that every
// array and the record list lie inside the table.
func setupRule(m *ruleMatch, rule []byte, chain bool, kind matchKind, bt, in, la []byte) bool {
	*m = ruleMatch{}
	var p int
	if chain {
		m.btCount = u16(rule, 0)
		m.bt = matcher{kind: kind, arr: sub(rule, 2), cd: bt}
		if 2+2*m.btCount > len(rule) {
			return false
		}
		p = 2 + 2*m.btCount
		m.inCount = u16(rule, p)
		p += 2
	} else {
		m.inCount = u16(rule, 0)
		p = 4
	}
	if m.inCount < 1 || m.inCount > maxContext {
		return false
	}
	m.in = matcher{kind: kind, arr: sub(rule, p), cd: in}
	p += 2 * (m.inCount - 1)
	if chain {
		m.laCnt = u16(rule, p)
		m.la = matcher{kind: kind, arr: sub(rule, p+2), cd: la}
		p += 2 + 2*m.laCnt
		m.nrec = u16(rule, p)
		p += 2
	} else {
		m.nrec = u16(rule, 2)
	}
	if p+4*m.nrec > len(rule) {
		return false
	}
	m.recs = sub(rule, p)
	return true
}

// applyContext3 handles format 3, where every sequence element is a
// coverage table.
func (c *ctx) applyContext3(st []byte, chain bool, m *ruleMatch) bool {
	b := c.b
	*m = ruleMatch{}
	var p int
	if chain {
		m.btCount = u16(st, 2)
		m.bt = matcher{kind: matchCoverage, arr: sub(st, 4), base: st}
		p = 4 + 2*m.btCount
		m.inCount = u16(st, p)
		p += 2
	} else {
		m.inCount = u16(st, 2)
		p = 6
	}
	if m.inCount < 1 || m.inCount > maxContext || p+2*m.inCount > len(st) {
		return false
	}
	if coverageIndex(subAt(st, p), b.ID[b.idx]) < 0 {
		return false
	}
	// The first glyph is checked above; the matcher covers the rest.
	m.in = matcher{kind: matchCoverage, arr: sub(st, p+2), base: st}
	p += 2 * m.inCount
	if chain {
		m.laCnt = u16(st, p)
		m.la = matcher{kind: matchCoverage, arr: sub(st, p+2), base: st}
		p += 2 + 2*m.laCnt
		m.nrec = u16(st, p)
		p += 2
	} else {
		m.nrec = u16(st, 4)
	}
	if p+4*m.nrec > len(st) || (chain && 4+2*m.btCount > len(st)) {
		return false
	}
	m.recs = sub(st, p)
	return c.applyRule(m)
}
