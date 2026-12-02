package indic

import (
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/ucd"
)

// Reordering classes. A character gets one for its place in the syllable
// (Microsoft's Indic development pages, "Reordering"): the characters of a
// syllable are sorted by class before the basic features run, and the
// glyphs that need a final place (pre-base matras, reph, pre-base-reordering
// consonants) are moved there afterwards. The numbers are the sort order;
// they fit the four bits kept in each glyph's properties.
const (
	posStart uint8 = iota
	posRaToBecomeReph
	posPreM
	posPreC
	posBaseC
	posAfterMain
	posAboveC
	posBeforeSub
	posBelowC
	posAfterSub
	posBeforePost
	posPostC
	posAfterPost
	posFinalC
	posSMVD
	posEnd
	numPos
)

// catRepha is the category of a character that is a reph by itself
// (Malayalam dot reph, U+0D4E). It follows the shapeprep categories.
const catRepha = uint8(shapeprep.IndicPlaceholder) + 1

// Glyph properties carry the shaper's state in their top byte, which the
// layout engine leaves alone: the reordering class in bits 24 to 27 and
// the category in bits 28 to 31. Category 0 marks a glyph outside any
// syllable.
const (
	posShift = 24
	catShift = 28
	infoMask = uint32(0xFF) << posShift
)

func catOf(p uint32) uint8 { return uint8(p >> catShift) }
func posOf(p uint32) uint8 { return uint8(p>>posShift) & 15 }
func withInfo(p uint32, cat, pos uint8) uint32 {
	return p&^infoMask | uint32(cat)<<catShift | uint32(pos)<<posShift
}

func isCons(c uint8) bool {
	switch shapeprep.IndicCat(c) {
	case shapeprep.IndicConsonant, shapeprep.IndicRa, shapeprep.IndicVowel, shapeprep.IndicPlaceholder:
		return c != catRepha
	}
	return false
}
func isJoiner(c uint8) bool {
	return c == uint8(shapeprep.IndicZWJ) || c == uint8(shapeprep.IndicZWNJ)
}

const (
	catRa   = uint8(shapeprep.IndicRa)
	catH    = uint8(shapeprep.IndicHalant)
	catN    = uint8(shapeprep.IndicNukta)
	catM    = uint8(shapeprep.IndicMatra)
	catZWJ  = uint8(shapeprep.IndicZWJ)
	catZWNJ = uint8(shapeprep.IndicZWNJ)
)

// charProps returns a character's category and its reordering class before
// the syllable is analysed. Matras take the class of the side they sit on;
// syllable modifiers and Vedic signs go to the end of the syllable; the
// classes of consonants are decided per syllable.
func charProps(r rune) (cat, pos uint8) {
	if r == 0x0D4E {
		return catRepha, posStart
	}
	c, p := shapeprep.IndicCategory(r)
	cat = uint8(c)
	switch c {
	case shapeprep.IndicConsonant, shapeprep.IndicRa, shapeprep.IndicVowel, shapeprep.IndicPlaceholder:
		pos = posBaseC
	case shapeprep.IndicNukta, shapeprep.IndicAnudatta:
		pos = posBelowC
	case shapeprep.IndicMatra:
		if r == 0x0CD5 || r == 0x0CD6 {
			// Kannada length marks go after everything that has a form of its own.
			return cat, posSMVD
		}
		switch p {
		case shapeprep.PosPre:
			pos = posPreM
		case shapeprep.PosAbove, shapeprep.PosBelow:
			pos = posAfterSub
		case shapeprep.PosPost:
			pos = posAfterPost
		default:
			pos = posAfterMain
		}
	case shapeprep.IndicModifier, shapeprep.IndicVedic:
		pos = posSMVD
	}
	return cat, pos
}

type rephPos uint8

const (
	rephBeforePost rephPos = iota
	rephBeforeSub
	rephAfterSub
	rephAfterMain
	rephAfterPost
)

type rephMode uint8

const (
	rephImplicit rephMode = iota // Ra, Halant forms a reph
	rephExplicit                 // Ra, Halant, ZWJ forms a reph
	rephAny                      // Ra, Halant forms a reph, with or without a ZWJ after it
	rephLog                      // a dedicated character (dot reph) is the reph
)

// config is how one script differs from the common Indic model, as the
// per-script pages describe it.
type config struct {
	virama  rune
	rephPos rephPos
	rephMode
	blwfPostOnly bool // below-base forms apply only after the base
	noHalf       bool // the script has no half forms (Tamil, Malayalam)
	malayalam    bool
}

func configFor(s ucd.Script) config {
	switch s {
	case ucd.Script_Deva:
		return config{virama: 0x094D}
	case ucd.Script_Beng:
		return config{virama: 0x09CD, rephPos: rephAfterSub}
	case ucd.Script_Guru:
		return config{virama: 0x0A4D, rephPos: rephBeforeSub}
	case ucd.Script_Gujr:
		return config{virama: 0x0ACD}
	case ucd.Script_Orya:
		return config{virama: 0x0B4D, rephPos: rephAfterMain}
	case ucd.Script_Taml:
		return config{virama: 0x0BCD, rephPos: rephAfterPost, noHalf: true}
	case ucd.Script_Telu:
		return config{virama: 0x0C4D, rephPos: rephAfterPost, rephMode: rephExplicit, blwfPostOnly: true}
	case ucd.Script_Knda:
		return config{virama: 0x0CCD, rephPos: rephAfterPost, rephMode: rephAny, blwfPostOnly: true}
	case ucd.Script_Mlym:
		return config{virama: 0x0D4D, rephPos: rephAfterMain, rephMode: rephLog, noHalf: true, malayalam: true}
	case ucd.Script_Sinh:
		return config{virama: 0x0DCA, rephPos: rephAfterPost, rephMode: rephExplicit}
	}
	return config{virama: 0x094D}
}
