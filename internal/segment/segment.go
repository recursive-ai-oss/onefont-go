// Package segment finds text boundaries for Unicode 17.0.0: grapheme
// cluster, word and sentence boundaries (UAX #29) and line break
// opportunities (UAX #14), all with the default rules and no tailoring.
//
// A Segmenter keeps its scratch buffers between calls. The algorithms scan
// the text once with bounded look-behind and look-ahead; none recurses.
package segment

import (
	"unicode/utf8"

	"recursiveai.org/go/onefont/internal/dict"
)

// MaxText is the most runes of a text that are processed; the per-unit
// scratch uses 32-bit indices.
const MaxText = 1<<31 - 8

// Segmenter finds boundaries in text. The zero value is ready to use. A
// Segmenter is not safe for concurrent use.
type Segmenter struct {
	// Dictionary makes Lines add word boundaries inside runs of Thai, Lao,
	// Khmer and Burmese text, which UAX #14 leaves to a dictionary.
	Dictionary bool

	dict  dict.Segmenter
	cuts  []int // scratch of the dictionary pass
	merge []Break

	runes []rune
	offs  []int // byte offset of every rune of the last decoded string, and its length

	// Per-unit scratch shared by the algorithms: the first rune index of
	// each unit, its class, and flag bits.
	start []int32
	typ   []uint8
	flag  []uint8
}

// Decode converts s to runes, replacing each invalid byte with U+FFFD as
// Go's range loop does, and records the byte offset of every rune. The
// returned slices are valid until the next Decode call.
func (s *Segmenter) Decode(str string) (runes []rune, offs []int) {
	s.runes = s.runes[:0]
	s.offs = s.offs[:0]
	for i := 0; i < len(str) && len(s.runes) < MaxText; {
		r, w := utf8.DecodeRuneInString(str[i:])
		s.runes = append(s.runes, r)
		s.offs = append(s.offs, i)
		i += w
	}
	s.offs = append(s.offs, len(str))
	return s.runes, s.offs
}

func growU8(s []uint8, n int) []uint8 {
	if cap(s) < n {
		return make([]uint8, n, n+n/4)
	}
	return s[:n]
}

func growI32(s []int32, n int) []int32 {
	if cap(s) < n {
		return make([]int32, n, n+n/4)
	}
	return s[:n]
}
