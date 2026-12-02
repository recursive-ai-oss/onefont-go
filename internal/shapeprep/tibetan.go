package shapeprep

// TibetanCat is the category of a character for the Tibetan analyser, from
// the character classes of Microsoft's Tibetan script development document.
// The value is also the letter the pattern uses.
type TibetanCat byte

// Tibetan categories.
const (
	TibetanOther         TibetanCat = 'X' // delimiters, brackets, signs and everything else
	TibetanHead          TibetanCat = 'L' // head letter (Lh)
	TibetanSubjoined     TibetanCat = 's' // subjoined letter (Ls)
	TibetanVowelAbove    TibetanCat = 'a' // Va
	TibetanVowelBelow    TibetanCat = 'b' // Vb
	TibetanVowelCompound TibetanCat = 'c' // Vc
	TibetanDigit         TibetanCat = 'D' // D
	TibetanLetterMod     TibetanCat = 'm' // letter modifier (Ml)
	TibetanDigitMod      TibetanCat = 'd' // digit modifier (Md)
	TibetanPlaceholder   TibetanCat = 'G' // generic base (GB)
	TibetanZWNJ          TibetanCat = 'Z'
	TibetanZWJ           TibetanCat = 'J'
)

// TibetanCategory returns the category of r.
func TibetanCategory(r rune) (TibetanCat, Position) {
	switch {
	case (r >= 0x0F40 && r <= 0x0F6C) || (r >= 0x0F88 && r <= 0x0F8C):
		return TibetanHead, PosNone
	case (r >= 0x0F8D && r <= 0x0F8F) || (r >= 0x0F90 && r <= 0x0FBC):
		return TibetanSubjoined, PosBelow
	case r == 0x0F72 || (r >= 0x0F7A && r <= 0x0F7D) || r == 0x0F80:
		return TibetanVowelAbove, PosAbove
	case r == 0x0F71 || r == 0x0F74:
		return TibetanVowelBelow, PosBelow
	case r == 0x0F73 || (r >= 0x0F75 && r <= 0x0F79) || r == 0x0F81:
		return TibetanVowelCompound, PosAbove
	case r >= 0x0F20 && r <= 0x0F33:
		return TibetanDigit, PosNone
	case r == 0x0F35 || r == 0x0F37 || r == 0x0F39 || r == 0x0F7E || r == 0x0F7F ||
		(r >= 0x0F82 && r <= 0x0F84) || r == 0x0F86 || r == 0x0F87 || r == 0x0FC6:
		return TibetanLetterMod, PosAbove
	case r == 0x0F18 || r == 0x0F19 || r == 0x0F3E || r == 0x0F3F:
		return TibetanDigitMod, PosAbove
	case r == 0x00A0 || r == 0x00D7 || r == 0x2012 || r == 0x2013 || r == 0x2014 || r == 0x2022 ||
		r == 0x25CC || (r >= 0x25FB && r <= 0x25FE):
		return TibetanPlaceholder, PosNone
	case r == 0x200C:
		return TibetanZWNJ, PosNone
	case r == 0x200D:
		return TibetanZWJ, PosNone
	}
	return TibetanOther, PosNone
}

// The stack of the Tibetan document is
//
//	Lh [Ls*] <[Va*] | [Vb] | [Vc]> [Ml]      and      D [Md]
//
// Real text stacks vowels of different kinds and several modifiers, which
// the document's shaping engine accepts without breaking the cluster, so the
// vowel and modifier parts here repeat in any order. A generic base takes the
// same marks as a head letter or digit.
const tibetanMarks = `[sabcmd]*`

var tibetanGrammar = compile(nil,
	[]SyllableKind{KindConsonant, KindNumber, KindStandalone, KindBroken},
	[]string{
		`L` + tibetanMarks,
		`D` + tibetanMarks,
		`G` + tibetanMarks,
		`[sabcmd]+`,
	})

// TibetanAnalyzer splits text into Tibetan stacks. The zero value is ready
// to use; it keeps buffers between calls and is not safe for concurrent use.
type TibetanAnalyzer struct {
	letters []byte
	cats    []TibetanCat
	pos     []Position
	sylls   []Syllable
}

// Analyze splits text into Tibetan stacks (Microsoft's Tibetan script
// development document, "Cluster analysis"): a head letter or digit with its
// subjoined letters, vowels and modifiers is one syllable, and marks without
// a base are broken and take a dotted circle. Other characters of the block
// are one-character non-clusters. Results tile text and are valid until the
// next call.
func (a *TibetanAnalyzer) Analyze(text []rune) (cats []TibetanCat, pos []Position, syllables []Syllable) {
	a.letters, a.cats, a.pos, a.sylls = a.letters[:0], a.cats[:0], a.pos[:0], a.sylls[:0]
	for _, r := range text {
		c, p := TibetanCategory(r)
		a.letters = append(a.letters, byte(c))
		a.cats = append(a.cats, c)
		a.pos = append(a.pos, p)
	}
	for i := 0; i < len(text); {
		n, kind := tibetanGrammar.next(a.letters[i:], false)
		a.sylls = append(a.sylls, Syllable{i, i + n, kind})
		i += n
	}
	return a.cats, a.pos, a.sylls
}
