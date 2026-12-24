package otlayout

// maxConditions is how many records and conditions are read to pick a feature
// variation.
const maxConditions = 1 << 16

// FeatureVariations (OpenType "Common table formats", FeatureVariations
// table): a list of condition sets, each paired with a table that replaces
// feature tables. At a design position the first record whose conditions all
// hold applies.

// matchCondition reports whether the Condition table at cond holds at the
// normalised coordinates. Only ConditionFormat 1 (an axis range) is
// defined for the layout tables this engine reads; a table of any other
// format never matches, as the specification says for unknown formats.
func matchCondition(cond []byte, coords []int16) bool {
	if len(cond) < 8 || u16(cond, 0) != 1 {
		return false
	}
	axis := u16(cond, 2)
	c := 0
	if axis < len(coords) {
		c = int(coords[axis])
	}
	return c >= i16(cond, 4) && c <= i16(cond, 6)
}

// featureSubstitution returns the FeatureTableSubstitution table of the first
// FeatureVariationRecord whose condition set holds at coords. It is nil when
// there is none, or the matching record has no substitution table (the
// record still ends the search: the first match wins).
func (t *Table) featureSubstitution(coords []int16) []byte {
	fv := t.featVars
	if len(fv) < 8 || u16(fv, 0) != 1 {
		return nil
	}
	n := min(u32(fv, 4), (len(fv)-8)/8)
	// Records may share one long condition set, so the conditions read are
	// counted over all of them.
	budget := maxConditions
	for i := range n {
		r := 8 + 8*i
		if budget <= 0 {
			break
		}
		if !conditionSetHolds(fv, u32(fv, r), coords, &budget) {
			continue
		}
		if o := u32(fv, r+4); o != 0 {
			return sub(fv, o)
		}
		return nil
	}
	return nil
}

// substituteFeature returns the feature table to use for feature index fi:
// the replacement the FeatureTableSubstitution subst lists for it, else the
// table's own.
func (t *Table) substituteFeature(subst []byte, fi int) []byte {
	if len(subst) >= 6 && u16(subst, 0) == 1 {
		n := min(u16(subst, 4), (len(subst)-6)/6)
		for i := range n {
			if u16(subst, 6+6*i) == fi {
				if f := sub(subst, u32(subst, 6+6*i+2)); len(f) >= 4 {
					return f
				}
				break
			}
		}
	}
	return t.feature(fi)
}

// conditionSetHolds evaluates the ConditionSet at offset off of fv. A null
// offset is an empty set and holds; so does a set of no conditions.
func conditionSetHolds(fv []byte, off int, coords []int16, budget *int) bool {
	*budget--
	if off == 0 {
		return true
	}
	cs := sub(fv, off)
	if len(cs) < 2 || u16(cs, 0) > (len(cs)-2)/4 {
		return false
	}
	for k := range u16(cs, 0) {
		if *budget--; *budget < 0 {
			return false
		}
		if !matchCondition(sub(cs, u32(cs, 2+4*k)), coords) {
			return false
		}
	}
	return true
}
