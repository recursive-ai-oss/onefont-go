package shapeprep

// MyanmarCat is the category of a character for the Myanmar shaper, from the
// symbol table of Microsoft's Myanmar script development document. The value
// is also the letter the syllable pattern uses.
type MyanmarCat byte

// Myanmar categories.
const (
	MyanmarOther       MyanmarCat = 'X' // punctuation, symbols, zero, reserved, other scripts
	MyanmarConsonant   MyanmarCat = 'C' // consonant (C)
	MyanmarKinziBase   MyanmarCat = 'k' // U+1004, U+101B, U+105A: consonants that can start a kinzi
	MyanmarIndVowel    MyanmarCat = 'I' // independent vowel (IV)
	MyanmarWa          MyanmarCat = 'W' // U+101D, U+1025, U+104E: bases that do not take a place in a stack
	MyanmarDigit       MyanmarCat = 'D' // digit one to nine (D)
	MyanmarPlaceholder MyanmarCat = 'G' // generic base (GB)
	MyanmarHalant      MyanmarCat = 'H' // U+1039 (H)
	MyanmarAsat        MyanmarCat = 's' // U+103A (As)
	MyanmarAnusvara    MyanmarCat = 'A' // U+1032, U+1036 (A)
	MyanmarDotBelow    MyanmarCat = 'B' // U+1037 (DB)
	MyanmarMedialYa    MyanmarCat = 'y' // MY
	MyanmarMedialRa    MyanmarCat = 'r' // MR
	MyanmarMedialWa    MyanmarCat = 'w' // MW
	MyanmarMedialHa    MyanmarCat = 'h' // MH
	MyanmarVPre        MyanmarCat = 'p' // pre-base vowel (VPre)
	MyanmarVAbove      MyanmarCat = 'u' // above-base vowel (VAbv)
	MyanmarVBelow      MyanmarCat = 'd' // below-base vowel (VBlw)
	MyanmarVPost       MyanmarCat = 't' // post-base vowel (VPst)
	MyanmarTone        MyanmarCat = 'T' // Pwo and other tones (PT)
	MyanmarVisarga     MyanmarCat = 'V' // visarga and Shan tones (V)
	MyanmarVS          MyanmarCat = 'v' // variation selector
	MyanmarZWNJ        MyanmarCat = 'Z'
	MyanmarZWJ         MyanmarCat = 'J'
)

// MyanmarCategory returns the category of r and where it sits relative to
// the base.
func MyanmarCategory(r rune) (MyanmarCat, Position) {
	switch r {
	case 0x1004, 0x101B, 0x105A:
		return MyanmarKinziBase, PosNone
	case 0x101D, 0x1025, 0x104E:
		// A halant before these ends the cluster: the marks it takes in the
		// document do not apply, and shaping engines start a new cluster.
		return MyanmarWa, PosNone
	case 0x1039:
		return MyanmarHalant, PosNone
	case 0x103A:
		return MyanmarAsat, PosAbove
	case 0x1032, 0x1036:
		return MyanmarAnusvara, PosAbove
	case 0x1037:
		return MyanmarDotBelow, PosBelow
	case 0x103B, 0x105E, 0x105F:
		return MyanmarMedialYa, PosPost
	case 0x103C:
		return MyanmarMedialRa, PosPre
	case 0x103D, 0x1082:
		return MyanmarMedialWa, PosBelow
	case 0x103E, 0x1060:
		return MyanmarMedialHa, PosBelow
	case 0x1031, 0x1084:
		return MyanmarVPre, PosPre
	case 0x102D, 0x102E, 0x1033, 0x1034, 0x1035, 0x1071, 0x1072, 0x1073, 0x1074, 0x1085, 0x1086, 0x109D:
		return MyanmarVAbove, PosAbove
	case 0x102F, 0x1030, 0x1058, 0x1059:
		return MyanmarVBelow, PosBelow
	case 0x102B, 0x102C, 0x1056, 0x1057, 0x1062, 0x1067, 0x1068, 0x1083:
		return MyanmarVPost, PosPost
	case 0x1063, 0x1064, 0x1069, 0x106A, 0x106B, 0x106C, 0x106D, 0xAA7B:
		return MyanmarTone, PosPost
	case 0x1038, 0x1087, 0x1088, 0x1089, 0x108A, 0x108B, 0x108C, 0x108D, 0x108F, 0x109A, 0x109B, 0x109C:
		return MyanmarVisarga, PosPost
	case 0x200C:
		return MyanmarZWNJ, PosNone
	case 0x200D:
		return MyanmarZWJ, PosNone
	case 0x00A0, 0x00D7, 0x2012, 0x2013, 0x2014, 0x2015, 0x2022, 0x25CC, 0x25FB, 0x25FC, 0x25FD, 0x25FE:
		return MyanmarPlaceholder, PosNone
	}
	switch {
	case r >= 0xFE00 && r <= 0xFE0F:
		return MyanmarVS, PosNone
	case (r >= 0x1041 && r <= 0x1049) || (r >= 0x1090 && r <= 0x1099):
		return MyanmarDigit, PosNone
	case (r >= 0x1021 && r <= 0x102A) || (r >= 0x1052 && r <= 0x1055):
		return MyanmarIndVowel, PosNone
	case (r >= 0x1000 && r <= 0x1020) || r == 0x103F || r == 0x104E || r == 0x1050 || r == 0x1051 ||
		(r >= 0x105B && r <= 0x105D) || r == 0x1061 || r == 0x1065 || r == 0x1066 ||
		(r >= 0x106E && r <= 0x1070) || (r >= 0x1075 && r <= 0x1081) || r == 0x108E ||
		(r >= 0xAA60 && r <= 0xAA6F) || (r >= 0xAA71 && r <= 0xAA76) || r == 0xAA7A:
		return MyanmarConsonant, PosNone
	}
	return MyanmarOther, PosNone
}

// The patterns are the "Cluster terminating in Halant" and "Complex cluster"
// forms of the Myanmar document. In its notation "( )" is zero or more. The
// kinzi K is U+1004, U+101B or U+105A, asat, virama, and a cluster that has
// one needs a base after it.
//
// The order of the parts is strict: the medials (ya, ra, wa, ha) come before
// the vowels, so a medial after a vowel starts a new, broken, cluster.
const (
	myanmarBase = `[CkIDGW]v?`
	myanmarK    = `ksH`
	myanmarBody = `(?:H[CkI]v?)*s*(?:ys?)?r?(?:ws?|w?hs?)?p*u*d*A*(?:Bs?)?` +
		`(?:th?s*u*A*(?:Bs?)?)*(?:T(?:A?B?s?|s?A?))*V*`
)

var myanmarGrammar = compile(nil,
	[]SyllableKind{KindConsonant, KindConsonant, KindBroken, KindBroken},
	[]string{
		// [K] <C | IV | D | GB> [VS] {H <C | IV> [VS]} H
		`(?:` + myanmarK + `)?` + myanmarBase + `(?:H[CkI]v?)*H`,
		// [K] base ... [J]
		`(?:` + myanmarK + `)?` + myanmarBase + myanmarBody + `J?`,
		// A kinzi without a base after it.
		myanmarK,
		// Marks without a base, after an optional joiner that was not part of the previous cluster.
		`J?[HsABypurwhdtTVu]+`,
	})

// MyanmarAnalyzer splits text into Myanmar syllables. The zero value is
// ready to use; it keeps buffers between calls and is not safe for
// concurrent use.
type MyanmarAnalyzer struct {
	letters []byte
	cats    []MyanmarCat
	pos     []Position
	sylls   []Syllable
}

// Analyze splits text into Myanmar syllables following Microsoft's Myanmar
// script development document ("Well-formed clusters" and "Analyzing the
// characters"). A kinzi with no consonant after it, and marks with no valid
// base, are KindBroken syllables that take a dotted circle. The kinzi of a
// valid syllable is part of it, and the shaper moves it after the base.
// Results tile text and are valid until the next call.
func (a *MyanmarAnalyzer) Analyze(text []rune) (cats []MyanmarCat, pos []Position, syllables []Syllable) {
	a.letters, a.cats, a.pos, a.sylls = a.letters[:0], a.cats[:0], a.pos[:0], a.sylls[:0]
	for _, r := range text {
		c, p := MyanmarCategory(r)
		a.letters = append(a.letters, byte(c))
		a.cats = append(a.cats, c)
		a.pos = append(a.pos, p)
	}
	for i := 0; i < len(text); {
		n, kind := myanmarGrammar.next(a.letters[i:], isMark(text[i]) && a.cats[i] != MyanmarOther)
		a.sylls = append(a.sylls, Syllable{i, i + n, kind})
		i += n
	}
	return a.cats, a.pos, a.sylls
}
