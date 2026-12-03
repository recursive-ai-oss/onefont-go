// Package shapeprep holds the character-level analysis that the complex
// script shapers run before and after glyph lookups: normalisation for
// shaping, Arabic joining, and syllable analysis for the Indic, USE, Khmer,
// Myanmar and Tibetan shapers, plus the Thai and Lao fix-ups.
//
// It works on []rune and per-rune output slices, knows nothing about fonts
// beyond a "does the font map this rune" callback, and produces no glyphs.
// Every function is iterative and linear (or n log n) in the text; none
// recurses on the input.
package shapeprep

import (
	"slices"

	"recursiveai.org/go/onefont/internal/ucd"
)

// Hangul syllable constants (Unicode Standard section 3.12).
const (
	hangulSBase  = 0xAC00
	hangulLBase  = 0x1100
	hangulVBase  = 0x1161
	hangulTBase  = 0x11A7
	hangulLCount = 19
	hangulVCount = 21
	hangulTCount = 28
	hangulNCount = hangulVCount * hangulTCount
	hangulSCount = hangulLCount * hangulNCount
)

// CombiningClass returns the Canonical_Combining_Class of r.
func CombiningClass(r rune) uint8 { return ucd.CombiningClass(r) }

// DecomposeOne returns the one-step canonical decomposition of r as a, b
// (b is 0 for a singleton mapping), including the algorithmic Hangul
// syllable mappings. ok is false when r has no canonical decomposition.
func DecomposeOne(r rune) (a, b rune, ok bool) {
	if r >= hangulSBase && r < hangulSBase+hangulSCount {
		si := r - hangulSBase
		if si%hangulTCount != 0 { // LVT: LV + T
			return hangulSBase + si/hangulTCount*hangulTCount, hangulTBase + si%hangulTCount, true
		}
		return hangulLBase + si/hangulNCount, hangulVBase + si%hangulNCount/hangulTCount, true
	}
	d := ucd.Decomposition(r)
	switch len(d) {
	case 1:
		return d[0], 0, true
	case 2:
		return d[0], d[1], true
	}
	return 0, 0, false
}

// ComposePair returns the primary composite of the starter a and the
// character b, including Hangul (L+V, LV+T) composition. It does not know
// the blocking rules; see [Normalizer].
func ComposePair(a, b rune) (rune, bool) {
	if a >= hangulLBase && a < hangulLBase+hangulLCount && b >= hangulVBase && b < hangulVBase+hangulVCount {
		return hangulSBase + ((a-hangulLBase)*hangulVCount+(b-hangulVBase))*hangulTCount, true
	}
	if a >= hangulSBase && a < hangulSBase+hangulSCount && (a-hangulSBase)%hangulTCount == 0 &&
		b > hangulTBase && b < hangulTBase+hangulTCount {
		return a + (b - hangulTBase), true
	}
	return ucd.Compose(a, b)
}

// AppendDecomposed appends the full canonical decomposition of r to dst (r
// itself when it has none). It uses an explicit stack, and the Unicode data
// bounds the depth, so it never recurses.
func AppendDecomposed(dst []rune, r rune) []rune {
	var stack [16]rune
	n := 0
	stack[n] = r
	n++
	for n > 0 {
		n--
		c := stack[n]
		a, b, ok := DecomposeOne(c)
		if !ok || n+2 > len(stack) {
			dst = append(dst, c)
			continue
		}
		if b != 0 {
			stack[n] = b
			n++
		}
		stack[n] = a
		n++
	}
	return dst
}

// ReorderMarks puts the marks of s in canonical order (UAX #15 canonical
// ordering algorithm): every maximal run of characters with a nonzero
// combining class is stably sorted by class. idx, when non-nil, is permuted
// the same way. It runs in n log n.
func ReorderMarks(s []rune, idx []int32) {
	for i := 0; i < len(s); {
		if ucd.CombiningClass(s[i]) == 0 {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && ucd.CombiningClass(s[j]) != 0 {
			j++
		}
		sorted := true
		for k := i + 1; k < j; k++ {
			if ucd.CombiningClass(s[k-1]) > ucd.CombiningClass(s[k]) {
				sorted = false
				break
			}
		}
		if !sorted {
			sortRun(s[i:j], idxSlice(idx, i, j))
		}
		i = j
	}
}

func idxSlice(idx []int32, i, j int) []int32 {
	if idx == nil {
		return nil
	}
	return idx[i:j]
}

type markPair struct {
	r   rune
	i   int32
	ccc uint8
}

func sortRun(s []rune, idx []int32) {
	ps := make([]markPair, len(s))
	for k, r := range s {
		ps[k] = markPair{r, 0, ucd.CombiningClass(r)}
		if idx != nil {
			ps[k].i = idx[k]
		}
	}
	slices.SortStableFunc(ps, func(a, b markPair) int { return int(a.ccc) - int(b.ccc) })
	for k, p := range ps {
		s[k] = p.r
		if idx != nil {
			idx[k] = p.i
		}
	}
}

// NormMode says how [Normalizer.Normalize] treats composed characters.
type NormMode uint8

const (
	// NormCompose decomposes characters the font cannot show whole, puts the
	// marks in canonical order, and recomposes pairs the font can show. It
	// is the shaping default: the result has a composed character exactly
	// where the font has a glyph for it, and base plus marks otherwise.
	NormCompose NormMode = iota
	// NormDecompose fully decomposes every character and orders the marks,
	// without recomposing, for shapers that want the pieces.
	NormDecompose
	// NormNone leaves the text as it is.
	NormNone
)

// Normalizer prepares text for shaping. Covers reports whether the font
// has a glyph for a character; nil means "every character". A Normalizer
// keeps scratch buffers between calls and is not safe for concurrent use.
type Normalizer struct {
	Covers func(r rune) bool
	Mode   NormMode
	// Hebrew also composes Hebrew base letters with points into the
	// presentation forms U+FB1D to U+FB4F where Covers allows it.
	Hebrew bool
	// NoHangulCompose stops conjoining jamo from being composed into
	// syllables (decomposition of syllables the font lacks stays). Scripts
	// other than Hangul show jamo as they are; only the Hangul shaper composes.
	NoHangulCompose bool
}

func (n *Normalizer) covers(r rune) bool { return n.Covers == nil || n.Covers(r) }

// Normalize appends the normalised form of src to dst and, when srcIdx is
// non-nil, appends for every output character the index in src of the
// character it came from (a composite maps to its starter, decomposed
// pieces to the decomposed character). It returns both extended slices.
//
// Decomposition of a character c = (a, b) is applied only when the font
// covers b (the mark), so that a font lacking the composed character but
// having the pieces shows the pieces, and a font with neither keeps c.
// Characters of Hangul are decomposed to jamo and recomposed under the same
// rule. The text is processed in stretches that begin at a starter, so work
// is linear in the text apart from the n log n mark sort.
func (n *Normalizer) Normalize(dst []rune, srcIdx []int32, src []rune) ([]rune, []int32) {
	if n.Mode == NormNone {
		dst = append(dst, src...)
		if srcIdx != nil {
			for i := range src {
				srcIdx = append(srcIdx, int32(i))
			}
		}
		return dst, srcIdx
	}
	want := srcIdx != nil
	for i := 0; i < len(src); {
		// A stretch is a starter and the marks after it.
		j := i + 1
		// Hangul vowel and final jamo are starters but compose into the
		// syllable before them, so they stay in the stretch.
		for j < len(src) && (ucd.CombiningClass(src[j]) != 0 || isHangulTrailing(src[j])) {
			j++
		}
		start := len(dst)
		base := len(srcIdx)
		for k := i; k < j; k++ {
			before := len(dst)
			dst = n.decompose(dst, src[k], j-i == 1)
			if want {
				for m := before; m < len(dst); m++ {
					srcIdx = append(srcIdx, int32(k))
				}
			}
		}
		var idx []int32
		if want {
			idx = srcIdx[base:]
		}
		ReorderMarks(dst[start:], idx)
		if n.Mode == NormCompose {
			dst, idx = n.compose(dst, idx, start)
			if want {
				srcIdx = append(srcIdx[:base], idx...)
			}
		}
		i = j
	}
	return dst, srcIdx
}

func isHangulTrailing(r rune) bool {
	return (r >= hangulVBase && r < hangulVBase+hangulVCount) || (r > hangulTBase && r < hangulTBase+hangulTCount)
}

// decompose appends r, decomposed as far as the font allows.
func (n *Normalizer) decompose(dst []rune, r rune, alone bool) []rune {
	if n.Mode == NormCompose && ucd.CombiningClass(r) == 0 && r < 0xC0 {
		return append(dst, r) // ASCII and Latin-1 punctuation have no decomposition
	}
	var stack [16]rune
	k := 0
	stack[k] = r
	k++
	for k > 0 {
		k--
		c := stack[k]
		a, b, ok := DecomposeOne(c)
		// A font that has a glyph for the character itself keeps it whole: the
		// composed form may be excluded from recomposition (Hebrew presentation
		// forms, singletons), and shaping prefers the shortest form the font has.
		// The deprecated combining marks (U+0340, U+0341, U+0343, U+0344)
		// are canonically the plain marks, whose glyphs the font positions.
		keep := alone && n.Covers != nil && n.Covers(c) && ucd.CombiningClass(c) == 0
		if !ok || k+2 > len(stack) || (n.Mode == NormCompose && (keep || b != 0 && !n.covers(b))) {
			dst = append(dst, c)
			continue
		}
		if b != 0 {
			stack[k] = b
			k++
		}
		stack[k] = a
		k++
	}
	return dst
}

// compose composes the stretch dst[start:] (a starter and ordered marks)
// where the font covers the composite. A mark is blocked from the starter
// when an earlier uncomposed mark has the same or a higher class (UAX #15
// canonical composition algorithm).
func (n *Normalizer) compose(dst []rune, idx []int32, start int) ([]rune, []int32) {
	s := dst[start:]
	if len(s) < 2 {
		return dst, idx
	}
	starter := s[0]
	out := 1
	lastCCC := -1
	for k := 1; k < len(s); k++ {
		c := s[k]
		cc := int(ucd.CombiningClass(c))
		if lastCCC < cc || lastCCC == -1 {
			if comp, ok := n.composite(starter, c); ok {
				starter = comp
				s[0] = comp
				continue
			}
		}
		s[out] = c
		if idx != nil {
			idx[out] = idx[k]
		}
		out++
		lastCCC = cc
	}
	return dst[:start+out], idx[:min(len(idx), out)]
}

func (n *Normalizer) composite(a, b rune) (rune, bool) {
	compose := ComposePair
	if n.NoHangulCompose {
		compose = ucd.Compose
	}
	if c, ok := compose(a, b); ok && n.covers(c) {
		return c, true
	}
	if n.Hebrew {
		if c, ok := ucd.ComposeHebrew(a, b); ok && n.Covers != nil && n.Covers(c) {
			return c, true
		}
	}
	return 0, false
}
