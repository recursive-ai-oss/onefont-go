package onefont

import (
	"iter"
	"slices"

	"recursiveai.org/go/onefont/internal/segment"
)

// LineBreak is a line break opportunity: the boundary at byte offset Pos,
// just before the character that starts there, or the end of the text.
type LineBreak struct {
	// Pos is the byte offset of the boundary, after 0 and up to len(text).
	Pos int
	// Mandatory is true when the line must end here (a hard line break).
	Mandatory bool
}

// Segmenter finds line break opportunities (UAX #14) and grapheme cluster,
// word and sentence boundaries (UAX #29) for Unicode 17.0.0, with the
// default rules and no tailoring: no locale rules and no abbreviation lists.
// The one addition is line breaking in Thai, Lao, Khmer and Burmese, which
// UAX #14 leaves to a dictionary: see [Segmenter.NoDictionary].
//
// The Append methods take a string and report byte offsets. Every kind
// reports the same thing, the boundaries after offset 0 up to len(text), so
// the last entry is always len(text) and text[prev:b] is the segment ending
// at b. A Segmenter keeps its buffers between calls, so one Segmenter reused
// for many texts allocates only while the buffers grow. The zero value is
// ready to use. A Segmenter is not safe for concurrent use.
//
// Invalid UTF-8 decodes to one U+FFFD per invalid byte, as Go's range loop
// does, so every invalid byte is a rune of its own. At most 2³¹−1 runes of a
// text are processed.
type Segmenter struct {
	// NoDictionary turns off dictionary line breaking. By default
	// AppendLineBreaks also allows a break between the words of a run of
	// Thai, Lao, Khmer or Burmese letters, found by matching word lists
	// built into the library, as browsers do; the rules of UAX #14 alone
	// (class SA, handled as alphabetic text) allow none inside the run. The
	// word lists do not cover every word: characters outside them stay
	// together up to the next word. The field is read at each call and
	// affects only line breaks.
	NoDictionary bool

	noASCII bool // tests: always take the general path

	s     segment.Segmenter
	lines []segment.Break // scratch of AppendLineBreaks
}

// AppendGraphemeBreaks appends to dst the extended grapheme cluster
// boundaries of text (UAX #29 rules GB1 to GB999) as byte offsets: the end of
// every cluster, ending with len(text). Offset 0 is not listed, so for a
// non-empty text the cluster i is text[prev:b] with prev the previous entry
// (0 for the first). Empty text has none.
func (s *Segmenter) AppendGraphemeBreaks(dst []int, text string) []int {
	runes, offs := s.s.Decode(text)
	return dropStart(mapOffsets(s.s.Graphemes(dst, runes), len(dst), offs), len(dst))
}

// AppendWordBreaks appends to dst the word boundaries of text (UAX #29 rules
// WB1 to WB999) as byte offsets: every boundary after offset 0, ending with
// len(text). Spaces and punctuation are segments of their own, so a boundary
// is not necessarily the edge of a word that a user would select. Empty text
// has none.
func (s *Segmenter) AppendWordBreaks(dst []int, text string) []int {
	runes, offs := s.s.Decode(text)
	return dropStart(mapOffsets(s.s.Words(dst, runes), len(dst), offs), len(dst))
}

// AppendSentenceBreaks appends to dst the sentence boundaries of text (UAX
// #29 rules SB1 to SB998) as byte offsets: every boundary after offset 0,
// ending with len(text). Empty text has none.
func (s *Segmenter) AppendSentenceBreaks(dst []int, text string) []int {
	runes, offs := s.s.Decode(text)
	return dropStart(mapOffsets(s.s.Sentences(dst, runes), len(dst), offs), len(dst))
}

// AppendLineBreaks appends to dst the line break opportunities of text (UAX
// #14 rules LB2 to LB31) as byte offsets, in increasing order. A break at
// Pos allows a line to end just before it. Like the other kinds, offset 0
// never appears and the end of the text always does; the end is Mandatory
// only when the text ends with a hard line break (LF, CR, CRLF, NEL, form
// feed, vertical tab or a line or paragraph separator). A break is Mandatory
// when the line must end there. Empty text has none.
//
// With a reused Segmenter and a dst that has room, a call allocates nothing
// once the Segmenter's buffers have grown; a dst without room, such as nil,
// grows once to fit the whole text.
func (s *Segmenter) AppendLineBreaks(dst []LineBreak, text string) []LineBreak {
	if len(text) < segment.MaxText && !s.noASCII && isASCII(text) {
		// ASCII text needs no decoding, no byte offsets and no dictionary.
		s.lines = s.s.LinesASCII(s.lines[:0], text)
		dst = slices.Grow(dst, len(s.lines))
		for _, b := range s.lines {
			dst = append(dst, LineBreak{Pos: b.Pos, Mandatory: b.Mandatory})
		}
		return dst
	}
	runes, offs := s.s.Decode(text)
	s.s.Dictionary = !s.NoDictionary
	s.lines = s.s.Lines(s.lines[:0], runes)
	dst = slices.Grow(dst, len(s.lines))
	for _, b := range s.lines {
		dst = append(dst, LineBreak{Pos: offs[b.Pos], Mandatory: b.Mandatory})
	}
	return dst
}

// isASCII reports whether every byte of text is below 0x80.
func isASCII(text string) bool {
	for i := 0; i < len(text); i++ {
		if text[i] >= 0x80 {
			return false
		}
	}
	return true
}

// dropStart removes a leading offset 0 from dst[from:]: the internal
// segmenter lists it, the public lists do not.
func dropStart(dst []int, from int) []int {
	if len(dst) > from && dst[from] == 0 {
		dst = append(dst[:from], dst[from+1:]...)
	}
	return dst
}

// mapOffsets converts the rune indices dst[from:] to byte offsets.
func mapOffsets(dst []int, from int, offs []int) []int {
	for i := from; i < len(dst); i++ {
		dst[i] = offs[dst[i]]
	}
	return dst
}

// GraphemeBreaks yields the extended grapheme cluster boundaries of text as
// byte offsets, as [Segmenter.AppendGraphemeBreaks] finds them: after offset
// 0, ending with len(text). Empty text has none. The breaks are found for the
// whole text before the first is yielded.
func GraphemeBreaks(text string) iter.Seq[int] {
	return func(yield func(int) bool) {
		var s Segmenter
		for _, b := range s.AppendGraphemeBreaks(nil, text) {
			if !yield(b) {
				return
			}
		}
	}
}

// Graphemes yields the extended grapheme clusters of text.
func Graphemes(text string) iter.Seq[string] {
	return segments(text, (*Segmenter).AppendGraphemeBreaks)
}

// WordBreaks yields the word boundaries of text as byte offsets, as
// [Segmenter.AppendWordBreaks] finds them.
func WordBreaks(text string) iter.Seq[int] {
	return func(yield func(int) bool) {
		var s Segmenter
		for _, b := range s.AppendWordBreaks(nil, text) {
			if !yield(b) {
				return
			}
		}
	}
}

// Words yields the segments between word boundaries of text, which include
// the spaces and punctuation between words.
func Words(text string) iter.Seq[string] {
	return segments(text, (*Segmenter).AppendWordBreaks)
}

// SentenceBreaks yields the sentence boundaries of text as byte offsets, as
// [Segmenter.AppendSentenceBreaks] finds them.
func SentenceBreaks(text string) iter.Seq[int] {
	return func(yield func(int) bool) {
		var s Segmenter
		for _, b := range s.AppendSentenceBreaks(nil, text) {
			if !yield(b) {
				return
			}
		}
	}
}

// Sentences yields the sentences of text, each with its closing punctuation
// and trailing white space.
func Sentences(text string) iter.Seq[string] {
	return segments(text, (*Segmenter).AppendSentenceBreaks)
}

// LineBreaks yields the line break opportunities of text as byte offsets, as
// [Segmenter.AppendLineBreaks] finds them.
func LineBreaks(text string) iter.Seq[LineBreak] {
	return func(yield func(LineBreak) bool) {
		var s Segmenter
		for _, b := range s.AppendLineBreaks(nil, text) {
			if !yield(b) {
				return
			}
		}
	}
}

// Lines yields the pieces of text between line break opportunities, each
// with the trailing spaces that stay on its line, and whether the line it
// ends is a forced break.
func Lines(text string) iter.Seq2[string, bool] {
	return func(yield func(string, bool) bool) {
		var s Segmenter
		prev := 0
		for _, b := range s.AppendLineBreaks(nil, text) {
			if !yield(text[prev:b.Pos], b.Mandatory) {
				return
			}
			prev = b.Pos
		}
	}
}

func segments(text string, find func(*Segmenter, []int, string) []int) iter.Seq[string] {
	return func(yield func(string) bool) {
		var s Segmenter
		prev := 0
		for _, b := range find(&s, nil, text) {
			if !yield(text[prev:b]) {
				return
			}
			prev = b
		}
	}
}
