package onefont

import (
	"iter"
	"sort"

	"recursiveai.org/go/onefont/internal/segment"
)

// LineBreak is a line break opportunity: the boundary just before the rune
// or byte at Pos (see [Segmenter]), or the end of the text.
type LineBreak = segment.Break

// Segmenter finds line break opportunities (UAX #14) and grapheme cluster,
// word and sentence boundaries (UAX #29) for Unicode 17.0.0, with the
// default rules and no tailoring: no locale rules, no dictionary for
// scripts without spaces, no abbreviation lists.
//
// The Append methods take a string and report byte offsets, or take runes
// and report rune indices (the Runes variants). A Segmenter keeps its
// buffers between calls, so one Segmenter reused for many texts allocates
// only while the buffers grow. The zero value is ready to use. A Segmenter
// is not safe for concurrent use.
//
// Invalid UTF-8 decodes to one U+FFFD per invalid byte, as Go's range loop
// does, so every invalid byte is a rune of its own. At most 2³¹−1 runes of a
// text are processed.
type Segmenter struct {
	s    segment.Segmenter
	next []int // breaks found for the Next methods, reused between calls
}

// AppendGraphemeBreaks appends to dst the extended grapheme cluster
// boundaries of text as byte offsets: 0, the start of every cluster, and
// len(text). Empty text has none.
func (g *Segmenter) AppendGraphemeBreaks(dst []int, text string) []int {
	runes, offs := g.s.Decode(text)
	return mapOffsets(g.s.Graphemes(dst, runes), len(dst), offs)
}

// AppendGraphemeBreaksRunes is [Segmenter.AppendGraphemeBreaks] for runes,
// reporting rune indices.
func (g *Segmenter) AppendGraphemeBreaksRunes(dst []int, text []rune) []int {
	return g.s.Graphemes(dst, text)
}

// AppendWordBreaks appends to dst the word boundaries of text (UAX #29
// rules WB1 to WB999) as byte offsets: 0, every boundary, and len(text).
// Spaces and punctuation are segments of their own, so a boundary is not
// necessarily the edge of a word that a user would select. Empty text has
// none.
func (g *Segmenter) AppendWordBreaks(dst []int, text string) []int {
	runes, offs := g.s.Decode(text)
	return mapOffsets(g.s.Words(dst, runes), len(dst), offs)
}

// AppendWordBreaksRunes is [Segmenter.AppendWordBreaks] for runes,
// reporting rune indices.
func (g *Segmenter) AppendWordBreaksRunes(dst []int, text []rune) []int {
	return g.s.Words(dst, text)
}

// AppendSentenceBreaks appends to dst the sentence boundaries of text (UAX
// #29 rules SB1 to SB998) as byte offsets: 0, every boundary, and
// len(text). Empty text has none.
func (g *Segmenter) AppendSentenceBreaks(dst []int, text string) []int {
	runes, offs := g.s.Decode(text)
	return mapOffsets(g.s.Sentences(dst, runes), len(dst), offs)
}

// AppendSentenceBreaksRunes is [Segmenter.AppendSentenceBreaks] for runes,
// reporting rune indices.
func (g *Segmenter) AppendSentenceBreaksRunes(dst []int, text []rune) []int {
	return g.s.Sentences(dst, text)
}

// NextWordBreak returns the first word boundary of text (as
// [Segmenter.AppendWordBreaks] finds them) after the byte offset after, or
// len(text) when there is none: after is the last boundary or beyond it.
// Pass a boundary of the text (0, len(text), or an offset from the breaks);
// for an offset inside a segment the result is the segment's end, which is
// not the end of the segment that starts there.
//
// Each call looks at the whole text, because a word boundary can depend on
// text far on either side of it; to walk a long text, take its breaks once
// with [Segmenter.AppendWordBreaks] or [WordBreaks] instead of calling this
// for each.
func (g *Segmenter) NextWordBreak(text string, after int) int {
	g.next = g.AppendWordBreaks(g.next[:0], text)
	return nextAfter(g.next, after, len(text))
}

// NextWordBreakRunes is [Segmenter.NextWordBreak] for runes, taking and
// returning rune indices.
func (g *Segmenter) NextWordBreakRunes(text []rune, after int) int {
	g.next = g.AppendWordBreaksRunes(g.next[:0], text)
	return nextAfter(g.next, after, len(text))
}

// NextSentenceBreak returns the first sentence boundary of text (as
// [Segmenter.AppendSentenceBreaks] finds them) after the byte offset after,
// or len(text) when there is none. It looks at the whole text on each call;
// see [Segmenter.NextWordBreak].
func (g *Segmenter) NextSentenceBreak(text string, after int) int {
	g.next = g.AppendSentenceBreaks(g.next[:0], text)
	return nextAfter(g.next, after, len(text))
}

// NextSentenceBreakRunes is [Segmenter.NextSentenceBreak] for runes, taking
// and returning rune indices.
func (g *Segmenter) NextSentenceBreakRunes(text []rune, after int) int {
	g.next = g.AppendSentenceBreaksRunes(g.next[:0], text)
	return nextAfter(g.next, after, len(text))
}

// nextAfter returns the first element of the increasing list breaks that is
// greater than after, or end when there is none.
func nextAfter(breaks []int, after, end int) int {
	i := sort.SearchInts(breaks, after+1)
	if i == len(breaks) {
		return end
	}
	return breaks[i]
}

// AppendLineBreaks appends to dst the line break opportunities of text (UAX
// #14 rules LB2 to LB31) as byte offsets, in increasing order. A break at
// Pos allows a line to end just before it. Position 0 never appears; the
// end of the text always does, and is Mandatory only when the text ends with
// a hard line break (LF, CR, CRLF, NEL, form feed, vertical tab or a line or
// paragraph separator). A break is Mandatory when the line must end there.
// Empty text has none.
func (g *Segmenter) AppendLineBreaks(dst []LineBreak, text string) []LineBreak {
	runes, offs := g.s.Decode(text)
	base := len(dst)
	dst = g.s.Lines(dst, runes)
	for i := base; i < len(dst); i++ {
		dst[i].Pos = offs[dst[i].Pos]
	}
	return dst
}

// AppendLineBreaksRunes is [Segmenter.AppendLineBreaks] for runes,
// reporting rune indices.
func (g *Segmenter) AppendLineBreaksRunes(dst []LineBreak, text []rune) []LineBreak {
	return g.s.Lines(dst, text)
}

// mapOffsets converts the rune indices dst[from:] to byte offsets.
func mapOffsets(dst []int, from int, offs []int) []int {
	for i := from; i < len(dst); i++ {
		dst[i] = offs[dst[i]]
	}
	return dst
}

// GraphemeBreaks yields the extended grapheme cluster boundaries of text as
// byte offsets: 0, the start of every cluster, and len(text). Empty text has
// none. The breaks are found for the whole text before the first is
// yielded.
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
		bs := find(&s, nil, text)
		for i := 1; i < len(bs); i++ {
			if !yield(text[bs[i-1]:bs[i]]) {
				return
			}
		}
	}
}
