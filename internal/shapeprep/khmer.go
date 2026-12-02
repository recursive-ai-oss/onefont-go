package shapeprep

import "recursiveai.org/go/onefont/internal/ucd"

// KhmerCat is the category of a character for the Khmer shaper, from the
// "Khmer" classes of Microsoft's Khmer script development document. The
// value is also the letter the syllable pattern uses.
type KhmerCat byte

// Khmer categories.
const (
	KhmerOther       KhmerCat = 'X' // not part of a Khmer syllable
	KhmerConsonant   KhmerCat = 'C' // consonant, except Ro
	KhmerRo          KhmerCat = 'R' // U+179A, the consonant with the Type 2 subscript
	KhmerIndVowel    KhmerCat = 'V' // independent vowel
	KhmerNumber      KhmerCat = 'N' // digit; a digit may base a syllable
	KhmerPlaceholder KhmerCat = 'P' // no-break space, dotted circle
	KhmerCoeng       KhmerCat = 'H' // U+17D2, which makes the next letter a subscript
	KhmerRobat       KhmerCat = 'B' // U+17CC
	KhmerShifter     KhmerCat = 'S' // register shifter, U+17C9 and U+17CA
	KhmerPreV        KhmerCat = 'p' // vowel before the base, U+17C1 to U+17C3
	KhmerBelowV      KhmerCat = 'l' // vowel below the base, U+17BB to U+17BD
	KhmerAboveV      KhmerCat = 'a' // vowel above the base (including U+17BE, split)
	KhmerPostV       KhmerCat = 't' // vowel after the base (including the split ones)
	KhmerAboveSign   KhmerCat = 'g' // sign above the base
	KhmerPostSign    KhmerCat = 'q' // sign after the base
	KhmerZWNJ        KhmerCat = 'Z'
	KhmerZWJ         KhmerCat = 'J'
)

// KhmerCategory returns the category of r and where it sits relative to the
// base.
func KhmerCategory(r rune) (KhmerCat, Position) {
	switch {
	case r == 0x179A:
		return KhmerRo, PosNone
	case r >= 0x1780 && r <= 0x17A2:
		return KhmerConsonant, PosNone
	case r >= 0x17A3 && r <= 0x17B5:
		return KhmerIndVowel, PosNone
	case r >= 0x17E0 && r <= 0x17E9:
		return KhmerNumber, PosNone
	case r == 0x00A0 || r == 0x25CC:
		return KhmerPlaceholder, PosNone
	case r == 0x17D2:
		return KhmerCoeng, PosNone
	case r == 0x17CC:
		return KhmerRobat, PosAbove
	case r == 0x17C9 || r == 0x17CA:
		return KhmerShifter, PosAbove
	case r >= 0x17C1 && r <= 0x17C3:
		return KhmerPreV, PosPre
	case r >= 0x17BB && r <= 0x17BD:
		return KhmerBelowV, PosBelow
	case (r >= 0x17B7 && r <= 0x17BA) || r == 0x17BE:
		return KhmerAboveV, PosAbove
	case r == 0x17B6 || r == 0x17BF || r == 0x17C0 || r == 0x17C4 || r == 0x17C5:
		return KhmerPostV, PosPost
	case r == 0x17C6 || r == 0x17CB || (r >= 0x17CD && r <= 0x17D1) || r == 0x17D3 || r == 0x17DD:
		return KhmerAboveSign, PosAbove
	case r == 0x17C7 || r == 0x17C8:
		return KhmerPostSign, PosPost
	case r == 0x200C:
		return KhmerZWNJ, PosNone
	case r == 0x200D:
		return KhmerZWJ, PosNone
	}
	return KhmerOther, PosNone
}

// The Khmer syllable pattern is the canonical order of the Khmer document,
//
//	Cons {COENG (Cons | IndV)} [PreV | BlwV] [RegShift] [AbvV] {AbvS} [PstV] [PstS]
//
// with Robat after the base and the register shifter placed where the
// document puts it, directly after the subscripts: a shifter after a vowel is
// out of order and starts a broken cluster. A COENG may end a syllable, with
// or without a following ZWJ; a ZWNJ ends it and stands alone.
const (
	khmerTail     = `(?:Z?S)?[pl]?a?g*t?q?`
	khmerNonEmpty = `(?:Z?S[pl]?a?g*t?q?|[pl]a?g*t?q?|ag*t?q?|g+t?q?|tq?|q)`
	khmerSubs     = `(?:H(?:[CRV]|J)?)*`
)

var khmerGrammar = compile(nil,
	[]SyllableKind{KindConsonant, KindStandalone, KindBroken, KindBroken},
	[]string{
		`[CRVN]B?` + khmerSubs + khmerTail,
		`PB?` + khmerSubs + khmerTail,
		// A coeng, or marks, without a base.
		`(?:H(?:[CRV]|J)?)+` + khmerTail,
		khmerNonEmpty + `|B`,
	})

// KhmerAnalyzer splits text into Khmer syllables. The zero value is ready
// to use; it keeps buffers between calls and is not safe for concurrent use.
type KhmerAnalyzer struct {
	letters []byte
	cats    []KhmerCat
	pos     []Position
	sylls   []Syllable
}

// Analyze splits text into Khmer syllables following Microsoft's Khmer
// script development document ("Analyze syllables and reorder characters",
// and "Invalid combining marks": a sign or vowel without a valid base, a
// vowel out of order, gets a dotted circle). It returns the category and
// position of every character and the syllables, which tile text. Results
// are valid until the next call.
func (a *KhmerAnalyzer) Analyze(text []rune) (cats []KhmerCat, pos []Position, syllables []Syllable) {
	a.letters, a.cats, a.pos, a.sylls = a.letters[:0], a.cats[:0], a.pos[:0], a.sylls[:0]
	for _, r := range text {
		c, p := KhmerCategory(r)
		a.letters = append(a.letters, byte(c))
		a.cats = append(a.cats, c)
		a.pos = append(a.pos, p)
	}
	for i := 0; i < len(text); {
		n, kind := khmerGrammar.next(a.letters[i:], isMark(text[i]) && a.cats[i] != KhmerOther)
		a.sylls = append(a.sylls, Syllable{i, i + n, kind})
		i += n
	}
	return a.cats, a.pos, a.sylls
}

// isMark reports whether r is a combining mark (Mn, Mc or Me), the
// characters that get a dotted circle when no valid base precedes them.
func isMark(r rune) bool {
	switch ucd.GeneralCategoryOf(r) {
	case ucd.GC_Mn, ucd.GC_Mc, ucd.GC_Me:
		return true
	}
	return false
}
