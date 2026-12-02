// Package ucd holds the Unicode character properties onefont needs, as
// compact two-stage lookup tables generated from the Unicode Character
// Database (see tools/ucdgen).
//
// The tables are the source of truth for every property: nothing here reads
// Go's unicode package, whose data follows an older Unicode release.
package ucd

import "sort"

// maxRune is the last code point.
const maxRune = 0x10FFFF

// Table8 maps every code point to a byte. The code point's high bits pick a
// block through idx and the low bits pick the entry inside it, so identical
// blocks are stored once.
type Table8 struct {
	shift uint
	idx   []uint16
	blk   []uint8
}

// Get returns the value for r, or the default value (0) when r is not a
// code point.
func (t *Table8) Get(r rune) uint8 {
	if uint32(r) > maxRune {
		return 0
	}
	u := uint32(r)
	return t.blk[int(t.idx[u>>t.shift])<<t.shift|int(u&(1<<t.shift-1))]
}

// Table16 is Table8 with 16-bit values.
type Table16 struct {
	shift uint
	idx   []uint16
	blk   []uint16
}

// Get returns the value for r, or 0 when r is not a code point.
func (t *Table16) Get(r rune) uint16 {
	if uint32(r) > maxRune {
		return 0
	}
	u := uint32(r)
	return t.blk[int(t.idx[u>>t.shift])<<t.shift|int(u&(1<<t.shift-1))]
}

// Bracket describes one paired bracket from BidiBrackets.txt.
type Bracket struct {
	Char rune // the bracket
	Pair rune // its Bidi_Paired_Bracket
	Open bool // Bidi_Paired_Bracket_Type is Open (otherwise Close)
}

// BracketOf returns the paired-bracket data of r, if r is a bracket.
func BracketOf(r rune) (Bracket, bool) {
	i := sort.Search(len(brackets), func(i int) bool { return brackets[i].Char >= r })
	if i < len(brackets) && brackets[i].Char == r {
		return brackets[i], true
	}
	return Bracket{}, false
}

// Mirror returns the Bidi_Mirroring_Glyph of r, if it has one.
func Mirror(r rune) (rune, bool) {
	i := sort.Search(len(mirrors), func(i int) bool { return mirrors[i][0] >= r })
	if i < len(mirrors) && mirrors[i][0] == r {
		return mirrors[i][1], true
	}
	return r, false
}
