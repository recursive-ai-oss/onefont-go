package shapeprep

import "recursiveai.org/go/onefont/internal/ucd"

// IndicCat is the shaping category of a character for the Indic shaper,
// from Microsoft's Indic script development documents ("Character
// properties" and the syllable patterns) and Indic_Syllabic_Category.
type IndicCat uint8

// Indic categories. The syllable patterns use the letter in the comment.
const (
	IndicOther       IndicCat = iota // X: not part of any Indic cluster
	IndicConsonant                   // C: consonant (also Consonant_Dead, _Final and the like)
	IndicRa                          // R: the consonant that forms a reph (Ra)
	IndicVowel                       // V: independent vowel
	IndicNukta                       // N
	IndicHalant                      // H: virama, and invisible stackers
	IndicZWNJ                        // Z
	IndicZWJ                         // J
	IndicMatra                       // M: dependent vowel and consonant medial
	IndicModifier                    // S: syllable modifier (bindu, visarga, gemination, tone, register shifter)
	IndicVedic                       // D: Vedic and other cantillation marks
	IndicAnudatta                    // A: U+0952, which may precede matras
	IndicPlaceholder                 // P: no-break space and dotted circle
)

// Position is where a combining character sits relative to its base,
// from Indic_Positional_Category.
type Position uint8

// Positions.
const (
	PosNone  Position = iota // consonants, vowels, signs without a position
	PosPre                   // to the left (pre-base matras)
	PosAbove                 // above the base
	PosBelow                 // below the base
	PosPost                  // to the right (post-base)
)

var indicLetter = [...]byte{
	IndicOther: 'X', IndicConsonant: 'C', IndicRa: 'R', IndicVowel: 'V', IndicNukta: 'N',
	IndicHalant: 'H', IndicZWNJ: 'Z', IndicZWJ: 'J', IndicMatra: 'M', IndicModifier: 'S',
	IndicVedic: 'D', IndicAnudatta: 'A', IndicPlaceholder: 'P',
}

// isRa lists the consonants that form a reph or below-base ra in each
// script (Microsoft's per-script documents name them).
func isRa(r rune) bool {
	switch r {
	case 0x0930, 0x09B0, 0x09F0, 0x0A30, 0x0AB0, 0x0B30, 0x0BB0, 0x0C30, 0x0CB0, 0x0D30, 0x0DBB:
		return true
	}
	return false
}

// IndicCategory returns the category and position of r.
func IndicCategory(r rune) (IndicCat, Position) {
	switch r {
	case 0x00A0, 0x25CC:
		return IndicPlaceholder, PosNone
	case 0x200C:
		return IndicZWNJ, PosNone
	case 0x200D:
		return IndicZWJ, PosNone
	case 0x0952:
		return IndicAnudatta, PosBelow
	}
	pos := positionOf(ucd.IndicPositionalCategoryOf(r))
	switch ucd.IndicSyllabicCategoryOf(r) {
	case ucd.InSC_Consonant:
		if isRa(r) {
			return IndicRa, pos
		}
		return IndicConsonant, pos
	case ucd.InSC_Consonant_Dead, ucd.InSC_Consonant_Final, ucd.InSC_Consonant_Head_Letter,
		ucd.InSC_Consonant_Initial_Postfixed, ucd.InSC_Consonant_Prefixed, ucd.InSC_Consonant_Subjoined,
		ucd.InSC_Consonant_With_Stacker, ucd.InSC_Consonant_Preceding_Repha:
		return IndicConsonant, pos
	case ucd.InSC_Vowel_Independent, ucd.InSC_Vowel:
		return IndicVowel, pos
	case ucd.InSC_Nukta:
		return IndicNukta, pos
	case ucd.InSC_Virama, ucd.InSC_Invisible_Stacker:
		return IndicHalant, pos
	case ucd.InSC_Vowel_Dependent, ucd.InSC_Consonant_Medial, ucd.InSC_Pure_Killer, ucd.InSC_Consonant_Killer:
		return IndicMatra, pos
	case ucd.InSC_Bindu, ucd.InSC_Visarga, ucd.InSC_Gemination_Mark, ucd.InSC_Syllable_Modifier,
		ucd.InSC_Tone_Mark, ucd.InSC_Register_Shifter, ucd.InSC_Consonant_Succeeding_Repha:
		return IndicModifier, pos
	case ucd.InSC_Cantillation_Mark:
		return IndicVedic, pos
	case ucd.InSC_Consonant_Placeholder:
		return IndicPlaceholder, pos
	}
	return IndicOther, PosNone
}

// positionOf folds Indic_Positional_Category into the four positions. A
// character with several (a split vowel) takes the first of pre, above,
// below, post; shapers decompose split vowels first, so this only matters
// for those left whole.
func positionOf(p ucd.IndicPositionalCategory) Position {
	switch p {
	case ucd.InPC_Left, ucd.InPC_Visual_Order_Left, ucd.InPC_Top_And_Left, ucd.InPC_Top_And_Left_And_Right,
		ucd.InPC_Left_And_Right, ucd.InPC_Bottom_And_Left, ucd.InPC_Top_And_Bottom_And_Left:
		return PosPre
	case ucd.InPC_Top, ucd.InPC_Top_And_Bottom, ucd.InPC_Top_And_Right, ucd.InPC_Top_And_Bottom_And_Right:
		return PosAbove
	case ucd.InPC_Bottom, ucd.InPC_Overstruck, ucd.InPC_Bottom_And_Right:
		return PosBelow
	case ucd.InPC_Right:
		return PosPost
	}
	return PosNone
}

// The patterns follow the three cluster forms of Microsoft's Indic
// documents (consonant, vowel-based and stand-alone syllables), written over
// the category letters. Where the documents are silent the patterns are
// permissive in the way their prose is: ZWJ and ZWNJ may precede a matra or
// sign, modifiers and Vedic signs repeat.
var indicGrammar = compile(nil,
	[]SyllableKind{KindConsonant, KindVowel, KindStandalone, KindBroken},
	[]string{
		// {C [N] <H [ZWx] | ZWx H>} C [N] [A] <H [ZWx] | {[ZWx] M [N] [H]}> {[ZWx] SM} {[ZWx] VD}
		`(?:[CR]N?(?:H[ZJ]?|[ZJ]H))*[CR]N?A?(?:H[ZJ]?|(?:[ZJ]?MN?H?)*)(?:[ZJ]?S)*(?:[ZJ]?D)*`,
		// [Ra H] V [N] [<[ZWx] H C | ZWJ C>] {M [N] [H]} {SM} {VD}
		`(?:RH)?VN?(?:[ZJ]?H[CR]|J[CR])?(?:[ZJ]?MN?H?)*(?:[ZJ]?S)*(?:[ZJ]?D)*`,
		// [Ra H] NBSP [N] [<[ZWx] H C>] {M [N] [H]} {SM} {VD}
		`(?:RH)?PN?(?:[ZJ]?H[CR])?(?:[ZJ]?MN?H?)*(?:[ZJ]?S)*(?:[ZJ]?D)*`,
		// Marks with no base: they get a dotted circle.
		`[ZJ]*[NMHSDA][ZJNMHSDA]*`,
	})

// IndicAnalyzer splits text into Indic syllables. The zero value is ready to
// use. It keeps buffers between calls and is not safe for concurrent use.
type IndicAnalyzer struct {
	letters []byte
	cats    []IndicCat
	pos     []Position
	sylls   []Syllable
}

// Analyze splits text into syllables (Microsoft's Indic script development
// documents, "Analyze the text": the syllable patterns) and assigns each
// character its category and position. The results tile text and are valid
// until the next call. Cases:
//
//   - a consonant, vowel or placeholder with its marks forms a
//     KindConsonant, KindVowel or KindStandalone syllable;
//   - marks that follow nothing a pattern accepts (a matra after a halant
//     that ended the previous syllable, a lone nukta or halant) form a
//     KindBroken syllable, which needs a dotted circle;
//   - every other character, including a lone ZWJ or ZWNJ, is a one-character
//     KindNonCluster syllable.
//
// Syllables are at most 512 characters; the pattern matching is linear.
func (a *IndicAnalyzer) Analyze(text []rune) (cats []IndicCat, pos []Position, syllables []Syllable) {
	a.letters = a.letters[:0]
	a.cats = a.cats[:0]
	a.pos = a.pos[:0]
	for _, r := range text {
		c, p := IndicCategory(r)
		a.letters = append(a.letters, indicLetter[c])
		a.cats = append(a.cats, c)
		a.pos = append(a.pos, p)
	}
	a.sylls = a.sylls[:0]
	for i := 0; i < len(text); {
		n, kind := indicGrammar.next(a.letters[i:], false)
		a.sylls = append(a.sylls, Syllable{i, i + n, kind})
		i += n
	}
	return a.cats, a.pos, a.sylls
}
