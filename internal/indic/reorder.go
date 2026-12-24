package indic

import (
	"slices"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/ucd"
)

// syllableEnd returns the end of the syllable that starts at i, or i+1 for
// a glyph outside any syllable.
func syllableEnd(b *otlayout.Buffer, i int) int {
	if b.Syllable[i] == 0 || catOf(b.Props[i]) == 0 {
		return i + 1
	}
	j := i + 1
	for j < len(b.ID) && b.Syllable[j] == b.Syllable[i] {
		j++
	}
	return j
}

func cat(b *otlayout.Buffer, i int) uint8 { return catOf(b.Props[i]) }
func pos(b *otlayout.Buffer, i int) uint8 { return posOf(b.Props[i]) }
func setPos(b *otlayout.Buffer, i int, p uint8) {
	b.Props[i] = withInfo(b.Props[i], catOf(b.Props[i]), p)
}

const (
	maxPosCache = 1024
	maxSyllable = 256 // glyphs of a syllable that is reordered
)

// consonantPos says where the face puts a consonant relative to the base:
// below it or after it when the face has a below-base or post-base form
// for the consonant with a halant, and posBaseC otherwise. The face is
// asked by trying the substitution features on halant and consonant, in
// either order (the new and the old specification differ in that).
func (s *Shaper) consonantPos(g uint32) uint8 {
	if p, ok := s.posCache[g]; ok {
		return p
	}
	// A script has a few hundred consonants; only substitutions made up by a
	// font ask about more, and each question runs the font's lookups.
	if len(s.posCache) >= maxPosCache {
		return posBaseC
	}
	if s.posCache == nil {
		s.posCache = map[uint32]uint8{}
	}
	s.probe = [3]uint32{s.virama, g, s.virama}
	would := func(t string) bool {
		return s.plan.WouldSubstitute(&s.scratch, tag(t), s.probe[0:2]) || s.plan.WouldSubstitute(&s.scratch, tag(t), s.probe[1:3])
	}
	p := posBaseC
	switch {
	case would("blwf"):
		p = posBelowC
	case would("pstf"), would("pref"):
		p = posPostC
	}
	s.posCache[g] = p
	return p
}

// initialReordering runs after the localised forms. It puts every
// syllable's characters in the order the basic features expect and sets the
// per-glyph masks of those features.
func (s *Shaper) initialReordering(b *otlayout.Buffer) {
	if s.virama != 0 && s.plan != nil {
		for i := range b.ID {
			p := b.Props[i]
			if catOf(p) != 0 && posOf(p) == posBaseC {
				setPos(b, i, s.consonantPos(b.ID[i]))
			}
		}
	}
	for i := 0; i < len(b.ID); {
		e := syllableEnd(b, i)
		if e > i+1 || catOf(b.Props[i]) != 0 {
			s.initialSyllable(b, i, e)
		}
		i = e
	}
}

func (s *Shaper) initialSyllable(b *otlayout.Buffer, start, end int) {
	cfg := &s.cfg
	base, limit := start, start
	hasReph := false
	// Reph: Ra and Halant at the start, when the script forms one (the
	// syllable has more after them).
	switch {
	case s.m.rphf != 0 && start+3 <= end && cat(b, start) == catRa && cat(b, start+1) == catH &&
		((cfg.rephMode == rephImplicit && !isJoiner(cat(b, start+2))) ||
			(cfg.rephMode == rephAny && cat(b, start+2) != catZWNJ) ||
			(cfg.rephMode == rephExplicit && cat(b, start+2) == catZWJ)):
		limit += 2
		for limit < end && isJoiner(cat(b, limit)) && cfg.rephMode != rephAny {
			limit++
		}
		hasReph = true
	case s.m.rphf != 0 && cfg.rephMode == rephLog && cat(b, start) == catRepha:
		limit++
		for limit < end && isJoiner(cat(b, limit)) {
			limit++
		}
		hasReph = true
	}
	// Base: the last consonant that has no below-base or post-base form
	// (post-base forms must follow below-base ones); a ZWJ after a halant
	// stops the search and the base lies after it.
	i, seenBelow, cand, found, zwjStop := end, false, -1, false, false
	for {
		i--
		if isCons(cat(b, i)) {
			p := pos(b, i)
			if p != posBelowC && (p != posPostC || seenBelow) {
				base, found = i, true
				break
			}
			if p == posBelowC {
				seenBelow = true
			}
			cand = i
			if cfg.blwfPostOnly {
				setPos(b, i, posFinalC)
			}
		} else if start < i && cat(b, i) == catZWJ && cat(b, i-1) == catH {
			zwjStop = true
			break
		}
		if i <= limit {
			break
		}
	}
	// With no consonant fit to be the base, the first one after the reph is.
	if !found && cand >= 0 && zwjStop && i == start+2 && hasReph && cfg.rephMode == rephAny {
		// Kannada: Ra, halant, ZWJ and a consonant with a below-base form.
		// The Ra stays the base and the form is made after it.
		base, hasReph = start, false
		// The joiner goes before the halant, so the form made from the halant
		// and the consonant stays clear of it.
		moveGlyph(b, start+2, start+1)
	} else if !found && cand >= 0 {
		base = cand
	} else if !found && zwjStop {
		base = end
	}
	// Pre-base-reordering Ra: mark the halant and Ra after the base.
	if s.m.pref != 0 && base+2 < end {
		for j := base + 1; j+1 < end; j++ {
			if cat(b, j) == catH && cat(b, j+1) == catRa {
				b.Mask[j] |= s.m.pref
				b.Mask[j+1] |= s.m.pref
				break
			}
		}
	}
	for j := start; j < base; j++ {
		setPos(b, j, min(posPreC, pos(b, j)))
	}
	if base < end {
		setPos(b, base, posBaseC)
	}
	if hasReph {
		setPos(b, start, posRaToBecomeReph)
	}
	// Halants, joiners and nuktas stay with what they follow.
	last := posStart
	for j := start; j < end; j++ {
		c := cat(b, j)
		if c == catH || c == catZWJ || c == catZWNJ || c == catN {
			setPos(b, j, last)
			if c == catH && last == posPreM {
				for k := j; k > start; k-- {
					if pos(b, k-1) != posPreM {
						setPos(b, j, pos(b, k-1))
						break
					}
				}
			}
		} else if pos(b, j) != posSMVD {
			last = pos(b, j)
		}
	}
	// Signs between two consonants after the base belong to the later one.
	lastC := base
	for j := base + 1; j < end; j++ {
		if isCons(cat(b, j)) {
			for k := lastC + 1; k < j; k++ {
				if pos(b, k) < posSMVD {
					setPos(b, k, pos(b, j))
				}
			}
			lastC = j
		} else if cat(b, j) == catM {
			lastC = j
		}
	}
	moved := s.sortSyllable(b, start, end)
	// Where the base is now.
	base = end
	for j := start; j < end; j++ {
		if pos(b, j) == posBaseC {
			base = j
			break
		}
	}
	if moved && base < end {
		// What follows the base was reordered: it shares the base's cluster.
		b.MergeClusters(base, end)
	}
	// Kannada: a joiner after the halant keeps the reph from forming.
	if !(cfg.rephMode == rephAny && start+2 < end && cat(b, start+2) == catZWJ && pos(b, start) == posRaToBecomeReph) {
		for j := start; j < end && pos(b, j) == posRaToBecomeReph; j++ {
			b.Mask[j] |= s.m.rphf
		}
	}
	pre := s.m.half | s.m.akhn | s.m.cjct
	if !cfg.blwfPostOnly {
		pre |= s.m.blwf
	}
	for j := start; j < base; j++ {
		if pos(b, j) != posRaToBecomeReph {
			b.Mask[j] |= pre
		}
	}
	if base < end {
		b.Mask[base] |= s.m.akhn | s.m.cjct
	}
	post := s.m.blwf | s.m.abvf | s.m.pstf
	for j := base + 1; j < end; j++ {
		b.Mask[j] |= post
	}
	// A ZWNJ stops the half forms of the consonants before it.
	for j := start + 1; j < end; j++ {
		if isJoiner(cat(b, j)) {
			if cat(b, j) == catZWNJ {
				k := j
				for {
					k--
					b.Mask[k] &^= s.m.half
					if k <= start || isCons(cat(b, k)) {
						break
					}
				}
			}
		}
	}
}

// sortSyllable orders the glyphs of [start,end) by reordering class,
// keeping the order within a class.
func (s *Shaper) sortSyllable(b *otlayout.Buffer, start, end int) bool {
	// A written syllable has a few dozen glyphs at most.
	if end-start > maxSyllable {
		return false
	}
	n := end - start
	var count [numPos + 1]int32
	sorted := true
	for i := start; i < end; i++ {
		count[pos(b, i)+1]++
		if i > start && pos(b, i) < pos(b, i-1) {
			sorted = false
		}
	}
	if sorted {
		return false
	}
	for k := 1; k <= int(numPos); k++ {
		count[k] += count[k-1]
	}
	s.order = slices.Grow(s.order[:0], n)[:n]
	for i := start; i < end; i++ {
		p := pos(b, i)
		s.order[count[p]] = int32(i)
		count[p]++
	}
	permute32(&s.tmp, b.ID, start, s.order)
	permute32(&s.tmp, b.Cluster, start, s.order)
	permute32(&s.tmp, b.Mask, start, s.order)
	permute32(&s.tmp, b.Props, start, s.order)
	permute32(&s.tmp, b.Cp, start, s.order)
	permute32(&s.tmp, b.Src, start, s.order)
	s.tmp8 = permuteGeneric(s.tmp8, b.Syllable, start, s.order)
	s.tmp16 = permuteGeneric(s.tmp16, b.LigID, start, s.order)
	s.tmp8 = permuteGeneric(s.tmp8, b.LigComp, start, s.order)
	return true
}

func permute32(tmp *[]uint32, a []uint32, start int, order []int32) {
	*tmp = permuteGeneric(*tmp, a, start, order)
}

// permuteGeneric rewrites a[start:start+len(order)] so that element k is the
// old a[order[k]].
func permuteGeneric[T any](tmp []T, a []T, start int, order []int32) []T {
	tmp = append(tmp[:0], a[start:start+len(order)]...)
	for k, o := range order {
		a[start+k] = tmp[int(o)-start]
	}
	return tmp
}

// moveGlyph moves glyph from to index to, shifting those in between.
func moveGlyph(b *otlayout.Buffer, from, to int) {
	if from == to {
		return
	}
	lo, hi, k := from, to+1, 1
	if from > to {
		lo, hi, k = to, from+1, from-to
	}
	rotate(b.ID[lo:hi], k)
	rotate(b.Cluster[lo:hi], k)
	rotate(b.Mask[lo:hi], k)
	rotate(b.Props[lo:hi], k)
	rotate(b.Cp[lo:hi], k)
	rotate(b.Src[lo:hi], k)
	rotate(b.Syllable[lo:hi], k)
	rotate(b.LigID[lo:hi], k)
	rotate(b.LigComp[lo:hi], k)
}

func formed(p uint32) bool {
	return p&otlayout.PropSubstituted != 0 && p&otlayout.PropLigatureSubst != 0 && p&otlayout.PropMultiplied == 0
}

// finalReordering runs after the basic features: it moves the glyphs that
// are placed by what the font did, the pre-base matras, the reph and the
// pre-base-reordering consonant, to their final places in each syllable.
func (s *Shaper) finalReordering(b *otlayout.Buffer) {
	for i := 0; i < len(b.ID); {
		e := syllableEnd(b, i)
		if catOf(b.Props[i]) != 0 {
			s.finalSyllable(b, i, e)
		}
		i = e
	}
}

func (s *Shaper) finalSyllable(b *otlayout.Buffer, start, end int) {
	cfg := &s.cfg
	tryPref := s.m.pref != 0
	// Find the base again: glyphs have been substituted since.
	base := start
	for ; base < end; base++ {
		if pos(b, base) >= posBaseC {
			if tryPref && base+1 < end {
				for i := base + 1; i < end; i++ {
					if b.Mask[i]&s.m.pref != 0 && !formed(b.Props[i]) {
						// A pref candidate that did not form: the base is here.
						base = i
						for base < end && cat(b, base) == catH {
							base++
						}
						if base < end {
							setPos(b, base, posBaseC)
						}
						tryPref = false
						break
					}
				}
			}
			if cfg.malayalam {
				// Skip over below-base forms the font did not make.
				for i := base + 1; i < end; i++ {
					for i < end && isJoiner(cat(b, i)) {
						i++
					}
					if i == end || cat(b, i) != catH {
						break
					}
					i++
					for i < end && isJoiner(cat(b, i)) {
						i++
					}
					if i < end && isCons(cat(b, i)) && pos(b, i) == posBelowC {
						base = i
						setPos(b, base, posBaseC)
					}
				}
			}
			if start < base && base < end && pos(b, base) > posBaseC {
				base--
			}
			break
		}
	}
	if base == end && start < base && cat(b, base-1) == catZWJ {
		base--
	}
	if base < end {
		for start < base && (cat(b, base) == catN || cat(b, base) == catH) {
			base--
		}
	}

	// Pre-base matras go just before the base, or after the last halant
	// before it when the font left the halant visible.
	if start+1 < end && start < base {
		newPos := base - 1
		if base == end {
			newPos = base - 2
		}
		if !cfg.noHalf {
			for newPos > start && !(cat(b, newPos) == catM || cat(b, newPos) == catH) {
				newPos--
			}
			if cat(b, newPos) == catH && pos(b, newPos) != posPreM {
				if newPos+1 < end && isJoiner(cat(b, newPos+1)) {
					newPos++
				}
			} else {
				newPos = start
			}
		}
		if start < newPos && pos(b, newPos) != posPreM {
			for i := newPos; i > start; i-- {
				if pos(b, i-1) == posPreM {
					oldPos := i - 1
					if oldPos < base && base <= newPos {
						base--
					}
					moveGlyph(b, oldPos, newPos)
					b.MergeClusters(newPos, min(end, base+1))
					newPos--
				}
			}
		} else {
			for i := start; i < base; i++ {
				if pos(b, i) == posPreM {
					b.MergeClusters(i, min(end, base+1))
					break
				}
			}
		}
	}

	// Reph goes where the script puts it.
	if start+1 < end && pos(b, start) == posRaToBecomeReph && formed(b.Props[start]) {
		newRph := s.rephTarget(b, start, base, end)
		b.MergeClusters(start, newRph+1)
		moveGlyph(b, start, newRph)
		if start < base && base <= newRph {
			base--
		}
	}

	// A pre-base-reordering consonant that formed moves before the base.
	if tryPref && base+1 < end {
		for i := base + 1; i < end; i++ {
			if b.Mask[i]&s.m.pref != 0 && formed(b.Props[i]) {
				newPos := base
				if !cfg.noHalf {
					for newPos > start && !(cat(b, newPos-1) == catM || cat(b, newPos-1) == catH) {
						newPos--
					}
				}
				if newPos > start && cat(b, newPos-1) == catH {
					if newPos < end && isJoiner(cat(b, newPos)) {
						newPos++
					}
				}
				b.MergeClusters(newPos, i+1)
				moveGlyph(b, i, newPos)
				break
			}
		}
	}

	// Clusters stay in order: if the moves above left them out of order, the
	// syllable is one cluster.
	for j := start + 1; j < end; j++ {
		if b.Cluster[j] < b.Cluster[j-1] {
			b.MergeClusters(start, end)
			break
		}
	}

	// A left matra at the start of a word takes the init feature.
	if pos(b, start) == posPreM && s.m.init != 0 {
		if start == 0 || !wordInternal(rune(b.Cp[start-1])) {
			b.Mask[start] |= s.m.init
		}
	}
}

// wordInternal reports whether a character before a syllable makes it
// continue a word: letters, marks and format characters do.
func wordInternal(r rune) bool {
	switch ucd.GeneralCategoryOf(r) {
	case ucd.GC_Cf, ucd.GC_Cn, ucd.GC_Co, ucd.GC_Cs, ucd.GC_Ll, ucd.GC_Lm, ucd.GC_Lo, ucd.GC_Lt, ucd.GC_Lu,
		ucd.GC_Mc, ucd.GC_Me, ucd.GC_Mn:
		return true
	}
	return false
}

// rephTarget finds the index the reph glyph at start moves to, following
// the numbered steps of the reordering description.
func (s *Shaper) rephTarget(b *otlayout.Buffer, start, base, end int) int {
	rp := s.cfg.rephPos
	afterHalant := func() (int, bool) {
		n := start + 1
		for n < base && cat(b, n) != catH {
			n++
		}
		if n < base && cat(b, n) == catH {
			if n+1 < base && isJoiner(cat(b, n+1)) {
				n++
			}
			return n, true
		}
		return 0, false
	}
	if rp != rephAfterPost {
		// Step 2: after the first explicit halant between reph and base.
		if n, ok := afterHalant(); ok {
			return n
		}
		// Step 3: after the main consonant.
		if rp == rephAfterMain {
			n := base
			for n+1 < end && pos(b, n+1) <= posAfterMain {
				n++
			}
			if n < end {
				return n
			}
		}
		// Step 4: before the first post-base consonant, matra or sign.
		if rp == rephAfterSub {
			n := base
			for n+1 < end {
				p := pos(b, n+1)
				if p == posPostC || p == posAfterPost || p == posSMVD {
					break
				}
				n++
			}
			if n < end {
				return n
			}
		}
	}
	// Step 5, as step 2.
	if n, ok := afterHalant(); ok {
		return n
	}
	// Step 6: the end of the syllable, before its signs.
	n := end - 1
	for n > start && pos(b, n) == posSMVD {
		n--
	}
	// Keep the reph before a halant that follows a matra, so it can interact
	// with the matra; a plain consonant and halant is left alone.
	if cat(b, n) == catH {
		for i := base + 1; i < n; i++ {
			if cat(b, i) == catM {
				n--
				break
			}
		}
	}
	return n
}

// rotate rotates s left by k: s[k] becomes s[0]. Three reversals, in place.
func rotate[T any](s []T, k int) {
	slices.Reverse(s[:k])
	slices.Reverse(s[k:])
	slices.Reverse(s)
}
