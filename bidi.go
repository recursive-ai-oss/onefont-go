package onefont

import (
	"iter"
	"slices"
	"sort"

	"recursiveai.org/go/onefont/internal/bidi"
	"recursiveai.org/go/onefont/internal/ucd"
)

// BidiLevel is an embedding level: even levels run left to right, odd
// levels right to left. Resolved levels run from 0 to 126; [BidiRemoved] marks
// a character that has none.
type BidiLevel uint8

// RTL reports whether the level is odd: text at it reads right to left.
// [BidiRemoved] is not a level and reports false.
func (l BidiLevel) RTL() bool { return l != BidiRemoved && l&1 == 1 }

// BidiRemoved is the level of a character that UAX #9 rule X9 removes:
// the embedding and override controls (LRE, RLE, LRO, RLO, PDF) and the
// boundary neutrals (BN, which include ZWJ and ZWNJ). Such a character has
// no level and takes no part in reordering. It is not the level of a
// neighbour.
const BidiRemoved BidiLevel = 0xFF

// BidiParagraph is the byte range [Start, End) of one paragraph of the
// resolved text and its resolved paragraph level. A paragraph ends after a
// paragraph separator, which belongs to it.
type BidiParagraph struct {
	Start, End int
	Level      BidiLevel
}

// Bidi resolves the Unicode Bidirectional Algorithm (UAX #9, Unicode 17.0.0)
// for a text: embedding levels, and the visual order of a line. It
// implements rules P2 to I2 for the paragraphs of the text, and L1 and L2
// for the lines you ask about; rules L3 and L4 (combining marks, mirroring)
// are left to the caller, see [BidiMirror].
//
// A Bidi keeps its buffers between calls, so one Bidi reused for many texts
// allocates only while its buffers grow. The zero value is ready to use. A
// Bidi is not safe for concurrent use; the slices it returns are valid until
// its next method call that resolves or returns levels, paragraphs or order.
//
// Positions that go in and come out of a Bidi (the start and end of a line,
// run and paragraph bounds, the entries of VisualOrder) are byte offsets in
// the resolved string. A line bound that falls inside a character moves to
// the end of that character, and bounds outside the text are clamped. Levels
// are the exception: there is one per rune, in text order, because every
// byte of a character has the character's level; [Bidi.NumRunes] counts them.
// Invalid UTF-8 decodes to one U+FFFD per invalid byte, as Go's range loop
// does. At most 2³¹−1 runes of a text are processed.
type Bidi struct {
	r     bidi.Resolver
	runes []rune
	offs  []int // byte offset of every rune of the last string, plus its length
	lv    []BidiLevel
	rlv   []BidiLevel // scratch of Runs
	il    []bidi.Level
	ord   []int
	paras []BidiParagraph
}

// ResolveBidi resolves text with a new [Bidi]. For repeated use, reuse one
// Bidi and call [Bidi.Resolve].
func ResolveBidi(text string, dir Direction) *Bidi {
	b := new(Bidi)
	b.Resolve(text, dir)
	return b
}

// Resolve resolves text, replacing any earlier result. dir is the base
// direction of every paragraph: [DirectionLTR] makes each one level 0,
// [DirectionRTL] level 1, and [DirectionAuto] takes each paragraph's
// direction from its first strong character (UAX #9 rules P2 and P3), left
// to right when it has none. An empty text has no paragraphs.
func (b *Bidi) Resolve(text string, dir Direction) {
	b.runes = b.runes[:0]
	b.offs = b.offs[:0]
	for i, r := range text {
		if len(b.runes) >= bidi.MaxText {
			break
		}
		b.runes = append(b.runes, r)
		b.offs = append(b.offs, i)
	}
	b.offs = append(b.offs, len(text))
	if len(b.runes) == bidi.MaxText {
		b.offs[len(b.offs)-1] = b.offs[len(b.offs)-2]
	}
	d := bidi.Auto
	switch dir {
	case DirectionLTR:
		d = bidi.LTR
	case DirectionRTL:
		d = bidi.RTL
	}
	b.r.Resolve(b.runes, d)
}

// NumRunes returns the number of runes of the resolved text, which is the
// length of [Bidi.Levels].
func (b *Bidi) NumRunes() int { return len(b.runes) }

// runeAt returns the index of the first rune that starts at or after byte
// offset off, clamped to the text.
func (b *Bidi) runeAt(off int) int {
	if len(b.offs) == 0 {
		return 0
	}
	return min(sort.SearchInts(b.offs, off), len(b.runes))
}

// byteAt returns the byte offset of rune i.
func (b *Bidi) byteAt(i int) int { return b.offs[max(0, min(i, len(b.offs)-1))] }

// Paragraphs returns the paragraphs of the text in order, with byte ranges.
// The result is valid until the next call to Resolve or Paragraphs.
func (b *Bidi) Paragraphs() []BidiParagraph {
	b.paras = b.paras[:0]
	for _, p := range b.r.Paragraphs() {
		b.paras = append(b.paras, BidiParagraph{b.byteAt(p.Start), b.byteAt(p.End), BidiLevel(p.Level)})
	}
	return b.paras
}

// ParagraphLevel returns the level of the first paragraph, or 0 for an empty
// text.
func (b *Bidi) ParagraphLevel() BidiLevel {
	if ps := b.r.Paragraphs(); len(ps) > 0 {
		return BidiLevel(ps[0].Level)
	}
	return 0
}

// Levels returns the level of every rune, in text order, with the text taken
// as a single line: rule L1 applies, so trailing white space and isolate
// controls, and anything before a separator, sit at their paragraph's level.
// Characters that rule X9 removes have the level [BidiRemoved]. The slice is
// valid until the next call to Levels or LineLevels.
func (b *Bidi) Levels() []BidiLevel {
	b.lv = b.lineLevels(b.lv, 0, len(b.runes))
	return b.lv
}

// lineLevels is LineLevels with rune indices, into dst[:0].
func (b *Bidi) lineLevels(dst []BidiLevel, lo, hi int) []BidiLevel {
	b.il = b.r.LineLevels(b.il, lo, hi)
	dst = dst[:0]
	for _, l := range b.il {
		dst = append(dst, BidiLevel(l))
	}
	return dst
}

// LineLevels returns the levels of the runes of the line text[start:end]
// after rule L1, one per rune, appended to dst[:0]. A line should lie within
// one paragraph.
func (b *Bidi) LineLevels(dst []BidiLevel, start, end int) []BidiLevel {
	return b.lineLevels(dst, b.runeAt(start), b.runeAt(end))
}

// VisualOrder returns the byte offsets of the runes of the line
// text[start:end] in visual order, left to right, after rules L1 and L2,
// appended to dst[:0]. Characters that rule X9 removes are left out.
func (b *Bidi) VisualOrder(dst []int, start, end int) []int {
	dst = b.r.VisualOrder(dst, b.runeAt(start), b.runeAt(end))
	for i, k := range dst {
		dst[i] = b.byteAt(k)
	}
	return dst
}

// BidiRun is a run of characters of one level that are contiguous in the
// text: the byte range [Start, End) at Level.
//
// A character that rule X9 removes (a joiner, a soft hyphen, a tag
// character, an embedding or override control) is in a run like any other:
// it counts at the level of the character before it, or at the paragraph
// level when there is none (UAX #9 section 5.2).
type BidiRun struct {
	Start, End int
	Level      BidiLevel
}

// RTL reports whether the run reads right to left.
func (r BidiRun) RTL() bool { return r.Level.RTL() }

// Runs yields the runs of the line text[start:end] in visual order, left to
// right. Each run lies at one level, and together the runs cover every byte
// of the line once; a right-to-left run is displayed backwards. The bounds
// are as for [Bidi.LineLevels]. The Bidi is used while the iteration runs.
func (b *Bidi) Runs(start, end int) iter.Seq[BidiRun] {
	return func(yield func(BidiRun) bool) {
		lo, hi := b.runeAt(start), b.runeAt(end)
		if lo >= hi {
			return
		}
		b.rlv = b.lineLevels(b.rlv, lo, hi)

		// Give removed characters their levels, and note where each run of
		// one level starts.
		paras := b.r.Paragraphs()
		pi := sort.Search(len(paras), func(i int) bool { return paras[i].End > lo })
		var prev BidiLevel
		b.ord = b.ord[:0]
		for i := range b.rlv {
			if k := lo + i; i == 0 || k == paras[pi].End {
				if k == paras[pi].End {
					pi++
				}
				prev = BidiLevel(paras[pi].Level)
			}
			if b.rlv[i] == BidiRemoved {
				b.rlv[i] = prev
			}
			prev = b.rlv[i]
			if i == 0 || b.rlv[i] != b.rlv[i-1] {
				b.ord = append(b.ord, i)
			}
		}

		// Rule L2 over whole runs: after the starts in b.ord come the run
		// numbers, which are put into visual order.
		n := len(b.ord)
		var top, lowOdd BidiLevel = 0, BidiRemoved
		for k := range n {
			l := b.rlv[b.ord[k]]
			top = max(top, l)
			if l&1 == 1 {
				lowOdd = min(lowOdd, l)
			}
			b.ord = append(b.ord, k)
		}
		order := b.ord[n:]
		level := func(k int) BidiLevel { return b.rlv[b.ord[k]] }
		for l := top; l >= lowOdd; l-- {
			for i := 0; i < n; i++ {
				j := i
				for j < n && level(order[j]) >= l {
					j++
				}
				if j > i {
					slices.Reverse(order[i:j])
					i = j
				}
			}
		}

		for _, k := range order {
			first, next := b.ord[k], len(b.rlv)
			if k+1 < n {
				next = b.ord[k+1]
			}
			if !yield(BidiRun{b.byteAt(lo + first), b.byteAt(lo + next), b.rlv[first]}) {
				return
			}
		}
	}
}

// BidiMirror returns the mirrored counterpart of r (UAX #9 rule L4,
// Bidi_Mirroring_Glyph): the character to display for r inside a
// right-to-left run, such as ")" for "(". It reports false when r has none.
func BidiMirror(r rune) (rune, bool) { return ucd.Mirror(r) }
