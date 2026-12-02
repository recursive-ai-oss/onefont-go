package otlayout

// WouldSubstitute reports whether the substitution lookups of feature would
// change the glyph sequence glyphs, if they were run on a buffer holding
// exactly those glyphs. A shaper uses it to probe what a font does with a
// consonant and a halant (does it have a below-base form, a post-base form?)
// before deciding how to reorder a syllable. The feature must be part of the
// plan; for a feature that is not, or a plan without GSUB, the answer is
// false. It uses a scratch buffer and leaves the plan alone.
func (p *Plan) WouldSubstitute(scratch *Buffer, feature Tag, glyphs []uint32) bool {
	tp := p.tables[GSUB]
	if tp == nil || len(glyphs) == 0 {
		return false
	}
	fmask, _, ok := p.FeatureMask(feature)
	if !ok {
		return false
	}
	b := scratch
	b.Reset()
	for _, g := range glyphs {
		b.Add(0, g, 0)
		b.Mask[len(b.Mask)-1] = ^uint32(0)
	}
	b.InitGlyphProps(p.gdef)
	n := b.Len()
	c := ctx{b: b, gdef: p.gdef, table: tp.table, gsub: true,
		ops: workBudget(n, tp.table.LookupCount()), maxLen: max(n*growthFactor, minGrowth)}
	for s := range tp.stages {
		for li := range tp.stages[s].lookups {
			pl := &tp.stages[s].lookups[li]
			if pl.mask&fmask == 0 {
				continue
			}
			c.run(pl)
			b.haveOut = false
			if b.Len() != n {
				return true
			}
			for i, g := range glyphs {
				if b.ID[i] != g {
					return true
				}
			}
		}
	}
	return false
}
