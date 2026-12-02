package shapeprep

import "strings"

// SyllableKind says what kind of cluster a syllable is.
type SyllableKind uint8

// Syllable kinds. A shaper treats each kind as the script's own shaping
// engine does: shape valid clusters, put a dotted circle on broken ones, and
// pass non-cluster characters through untouched.
const (
	// KindNonCluster is a character that forms no cluster with its
	// neighbours: punctuation, digits, symbols, spaces, other scripts.
	KindNonCluster SyllableKind = iota
	// KindConsonant is a cluster based on a consonant (or, in USE, a base).
	KindConsonant
	// KindVowel is a cluster based on an independent vowel.
	KindVowel
	// KindStandalone is a cluster based on a placeholder (no-break space or
	// dotted circle) that carries marks.
	KindStandalone
	// KindSymbol is a symbol with its modifiers (USE).
	KindSymbol
	// KindNumber is a number cluster joined by number joiners (USE).
	KindNumber
	// KindBroken is a cluster that has marks but no valid base. The shaper
	// inserts a dotted circle (U+25CC) before the syllable's first character
	// and treats it as the base. See [Syllable.NeedsDottedCircle].
	KindBroken
)

// Syllable is a run of characters shaped as one unit: text[Start:End].
// Syllables returned by an analyser tile the text in order, with no gaps and
// no empty syllable.
type Syllable struct {
	Start, End int
	Kind       SyllableKind
}

// NeedsDottedCircle reports whether the shaper inserts a dotted circle at
// the start of the syllable to serve as its base.
func (s Syllable) NeedsDottedCircle() bool { return s.Kind == KindBroken }

// maxSyllable bounds how far a cluster grammar looks ahead, and so the length
// of a syllable. A syllable that would be longer is cut at this many
// characters, which keeps matching bounded on hostile text. It is far beyond
// any real cluster.
const maxSyllable = 512

// grammar matches clusters over text written as one byte per character, each
// byte the character's category letter. Each kind has its own pattern; the
// longest match wins and ties go to the earlier kind, as in a scanner built
// from the same patterns. The matching is linear in the text it looks at.
type grammar struct {
	kinds []SyllableKind
	progs []nfaProg
	pats  []string // the expanded patterns, for tests
}

// compile builds a grammar from patterns written with <Name> tokens, which
// expand to the category's byte through names.
func compile(names map[string]string, kinds []SyllableKind, patterns []string) *grammar {
	g := &grammar{kinds: kinds}
	for _, p := range patterns {
		for n, b := range names {
			p = strings.ReplaceAll(p, "<"+n+">", b)
		}
		if strings.Contains(p, "<") {
			panic("shapeprep: unexpanded token in pattern " + p)
		}
		g.progs = append(g.progs, compileNFA(p))
		g.pats = append(g.pats, p)
	}
	return g
}

// next returns the length and kind of the syllable at the start of cats
// (which is never empty). A character no pattern accepts forms a syllable
// of its own: broken when mark is true, otherwise a non-cluster.
func (g *grammar) next(cats []byte, mark bool) (int, SyllableKind) {
	if len(cats) > maxSyllable {
		cats = cats[:maxSyllable]
	}
	best, bestKind := 0, KindNonCluster
	s := nfaPool.Get().(*nfaScratch)
	for i, pr := range g.progs {
		if n := pr.longest(cats, s); n > best {
			best, bestKind = n, g.kinds[i]
		}
	}
	nfaPool.Put(s)
	if best == 0 {
		if mark {
			return 1, KindBroken
		}
		return 1, KindNonCluster
	}
	return best, bestKind
}
