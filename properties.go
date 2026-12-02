package onefont

import "recursiveai.org/go/onefont/internal/ucd"

// JoiningType is a character's Joining_Type, the Unicode property that says
// how a cursive script's letters connect to their neighbours (UAX #44,
// ArabicShaping.txt).
type JoiningType uint8

// The Joining_Type values.
const (
	// JoiningNone (U, Non_Joining) joins to neither neighbour. It is the
	// value of every character no other value is listed for.
	JoiningNone JoiningType = iota
	// JoiningCauses (C, Join_Causing) forces a join without a form of its own,
	// like the tatweel or the zero width joiner.
	JoiningCauses
	// JoiningDual (D, Dual_Joining) joins to the letter before and to the
	// letter after.
	JoiningDual
	// JoiningLeft (L, Left_Joining) joins only to the letter after it in
	// logical order.
	JoiningLeft
	// JoiningRight (R, Right_Joining) joins only to the letter before it in
	// logical order.
	JoiningRight
	// JoiningTransparent (T) does not interrupt a join: combining marks and
	// format controls.
	JoiningTransparent
)

// String returns the Unicode short name of the value: "U", "C", "D", "L", "R"
// or "T".
func (j JoiningType) String() string {
	switch j {
	case JoiningCauses:
		return "C"
	case JoiningDual:
		return "D"
	case JoiningLeft:
		return "L"
	case JoiningRight:
		return "R"
	case JoiningTransparent:
		return "T"
	}
	return "U"
}

// JoiningTypeOf returns the Joining_Type of r in Unicode 17.0.0. Code points
// that are not characters, and values outside the Unicode range, are
// JoiningNone.
func JoiningTypeOf(r rune) JoiningType {
	switch ucd.JoiningTypeOf(r) {
	case ucd.JT_C:
		return JoiningCauses
	case ucd.JT_D:
		return JoiningDual
	case ucd.JT_L:
		return JoiningLeft
	case ucd.JT_R:
		return JoiningRight
	case ucd.JT_T:
		return JoiningTransparent
	}
	return JoiningNone
}

// IsEastAsianWide reports whether r's East_Asian_Width is Fullwidth (F), Wide
// (W) or Halfwidth (H) in Unicode 17.0.0: the characters a layout engine sets
// as a full em or as a narrow cell next to them, as East Asian text does.
// Ambiguous (A), Neutral (N) and Narrow (Na) characters are not wide.
func IsEastAsianWide(r rune) bool {
	switch ucd.EastAsianWidthOf(r) {
	case ucd.EA_F, ucd.EA_W, ucd.EA_H:
		return true
	}
	return false
}

// IsSyllableScript reports whether r belongs to a script that is shaped in
// reordering syllables, in which vowel signs, medials or subscripts move,
// stack or change form around a base letter. The scripts are Devanagari,
// Bengali, Gurmukhi, Gujarati, Oriya, Tamil, Telugu, Kannada, Malayalam,
// Sinhala, Khmer, Myanmar, Tibetan, Balinese and Javanese, by each
// character's Script property in Unicode 17.0.0. Thai and Lao, which only
// move a leading vowel, and every other script are not, and neither are
// common and inherited characters: a mark shared between scripts has no
// script of its own to ask.
func IsSyllableScript(r rune) bool {
	switch ucd.ScriptOf(r) {
	case ucd.Script_Deva, ucd.Script_Beng, ucd.Script_Guru, ucd.Script_Gujr, ucd.Script_Orya,
		ucd.Script_Taml, ucd.Script_Telu, ucd.Script_Knda, ucd.Script_Mlym, ucd.Script_Sinh,
		ucd.Script_Khmr, ucd.Script_Mymr, ucd.Script_Tibt, ucd.Script_Bali, ucd.Script_Java:
		return true
	}
	return false
}
