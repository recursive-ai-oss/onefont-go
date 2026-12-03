package shapeprep

import "recursiveai.org/go/onefont/internal/ucd"

// JoinForm is the contextual form of a character in a cursive script.
type JoinForm uint8

// Contextual forms. They name the OpenType features that select them
// (isol, init, medi, fina, plus the Syriac fin2, fin3 and med2).
const (
	// FormNone is for characters that take no form: transparent marks,
	// joiners and every character that does not join.
	FormNone JoinForm = iota
	FormIsol
	FormInit
	FormMedi
	FormFina
	// FormFin2 is an Alaph that ends a word after a letter it cannot join to
	// that is not Dalath or Rish.
	FormFin2
	// FormFin3 is an Alaph that ends a word after Dalath or Rish.
	FormFin3
	// FormMed2 is an Alaph joined to the letter before it that is followed by
	// a letter: it cannot join forward, so the word goes on after it.
	FormMed2
)

// String returns the feature tag of the form, or "" for FormNone.
func (f JoinForm) String() string {
	return [...]string{"", "isol", "init", "medi", "fina", "fin2", "fin3", "med2"}[min(f, FormMed2)]
}

// joinsBack and joinsForward say whether a joining type connects to the
// character before or after it (Unicode Standard chapter 9, Arabic: rules
// R1 to R7 and the joining-type table). Join_Causing (C) connects both ways
// but takes no form itself.
func joinsBack(t ucd.JoiningType) bool { return t == ucd.JT_R || t == ucd.JT_D || t == ucd.JT_C }

func joinsForward(t ucd.JoiningType) bool { return t == ucd.JT_L || t == ucd.JT_D || t == ucd.JT_C }

// JoiningForms appends to dst, for every character of text, its contextual
// form, and returns the extended slice. It follows Unicode chapter 9 and
// Microsoft's Arabic and Syriac shaping documents:
//
//   - a Dual_Joining (D) character joins to a neighbour that connects to it;
//     a Right_Joining (R) one only to the character before it; a Left_Joining
//     (L) one only to the character after it;
//   - Transparent (T) characters, such as marks, are skipped when looking
//     for the neighbour, and take no form;
//   - ZWJ (Join_Causing) connects to both neighbours and ZWNJ (Non_Joining)
//     to none; neither takes a form;
//   - a Syriac Alaph that joins the letter before it is FormMed2 when a letter
//     follows it and FormFina when the word ends. One after a letter that does
//     not join forward is FormIsol when a letter follows, and at the end of the
//     word FormFin2, or FormFin3 after Dalath or Rish.
//
// Rule: the form is Init when only the next character connects, Fina when
// only the previous does, Medi when both do, Isol when neither does.
// The scan is linear and allocation-free besides growing dst.
func JoiningForms(dst []JoinForm, text []rune) []JoinForm {
	base := len(dst)
	for range text {
		dst = append(dst, FormNone)
	}
	forms := dst[base:]

	// Backward pass: forms[i] temporarily holds 1 when the next
	// non-transparent character connects backward.
	nextJoinsBack := false
	for i := len(text) - 1; i >= 0; i-- {
		t := ucd.JoiningTypeOf(text[i])
		if t == ucd.JT_T {
			if nextJoinsBack {
				forms[i] = 1
			}
			continue
		}
		if nextJoinsBack {
			forms[i] = 1
		}
		nextJoinsBack = joinsBack(t)
	}

	prevJoinsForward := false
	var prevGroup ucd.JoiningGroup = ucd.JG_No_Joining_Group
	havePrev := false
	for i, r := range text {
		next := forms[i] == 1
		forms[i] = FormNone
		t := ucd.JoiningTypeOf(r)
		if t == ucd.JT_T {
			continue
		}
		prev := prevJoinsForward
		g := ucd.JoiningGroupOf(r)
		if t == ucd.JT_C && r != 0x200D {
			// Tatweel and the other printing join causers connect both ways
			// like a Dual_Joining letter and take its forms; only the
			// joiner itself, which has no glyph, takes none.
			t = ucd.JT_D
		}
		switch t {
		case ucd.JT_D:
			switch {
			case prev && next:
				forms[i] = FormMedi
			case prev:
				forms[i] = FormFina
			case next:
				forms[i] = FormInit
			default:
				forms[i] = FormIsol
			}
		case ucd.JT_R:
			switch {
			case prev && next && g == ucd.JG_Alaph:
				forms[i] = FormMed2
			case prev:
				forms[i] = FormFina
			case g == ucd.JG_Alaph && next:
				forms[i] = FormIsol
			case g == ucd.JG_Alaph && havePrev && prevGroup == ucd.JG_Dalath_Rish:
				forms[i] = FormFin3
			case g == ucd.JG_Alaph && havePrev && ucd.JoiningTypeOf(lastBase(text, i)) == ucd.JT_R:
				forms[i] = FormFin2
			default:
				forms[i] = FormIsol
			}
		case ucd.JT_L:
			if next {
				forms[i] = FormInit
			} else {
				forms[i] = FormIsol
			}
		}
		prevJoinsForward = joinsForward(ucd.JoiningTypeOf(r))
		prevGroup, havePrev = g, true
	}
	return dst
}

// lastBase returns the closest character before text[i] that is not
// transparent. It is only called when one exists.
func lastBase(text []rune, i int) rune {
	for j := i - 1; j >= 0; j-- {
		if ucd.JoiningTypeOf(text[j]) != ucd.JT_T {
			return text[j]
		}
	}
	return 0
}
