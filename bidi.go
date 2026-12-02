package onefont

import (
	"iter"

	"recursiveai.org/go/onefont/internal/bidi"
	"recursiveai.org/go/onefont/internal/ucd"
)

// BidiDirection is the base direction of the paragraphs of a text.
type BidiDirection uint8

// Base directions for [Bidi.ResolveString] and [Bidi.ResolveRunes].
const (
	// BidiAuto takes each paragraph's direction from its first strong
	// character (UAX #9 rules P2 and P3), left to right when it has none.
	BidiAuto = BidiDirection(bidi.Auto)
	// BidiLTR makes every paragraph left to right (level 0).
	BidiLTR = BidiDirection(bidi.LTR)
	// BidiRTL makes every paragraph right to left (level 1).
	BidiRTL = BidiDirection(bidi.RTL)
)

// BidiLevel is an embedding level: even levels run left to right, odd
// levels right to left. Resolved levels run from 0 to 126.
type BidiLevel = bidi.Level

// BidiRemoved is the level of a character that UAX #9 rule X9 removes:
// the embedding and override controls (LRE, RLE, LRO, RLO, PDF) and the
// boundary neutrals (BN, which include ZWJ and ZWNJ). Such a character has
// no level and takes no part in reordering. It is not the level of a
// neighbour.
const BidiRemoved = bidi.Removed

// BidiParagraph is the rune range [Start, End) of one paragraph and its
// resolved paragraph level. A paragraph ends after a paragraph separator,
// which belongs to it.
type BidiParagraph = bidi.Paragraph

// Bidi resolves the Unicode Bidirectional Algorithm (UAX #9, Unicode 17.0.0)
// for a text: embedding levels, and the visual order of a line. It
// implements rules P2 to I2 for the paragraphs of the text, and L1 and L2
// for the lines you ask about; rules L3 and L4 (combining marks, mirroring)
// are left to the caller, see [BidiMirror].
//
// A Bidi keeps its buffers between calls, so one Bidi reused for many texts
// allocates only while its buffers grow. The zero value is ready to use. A
// Bidi is not safe for concurrent use; the slices it returns are valid until
// its next method call that resolves or returns levels.
//
// Positions are indices of runes (code points) of the text, not bytes; for a
// string, [Bidi.ByteOffset] converts. Invalid UTF-8 decodes to one U+FFFD
// per invalid byte, as Go's range loop does. At most 2³¹−1 runes of a text
// are processed.
type Bidi struct {
	r     bidi.Resolver
	runes []rune
	offs  []int // byte offset of every rune of the last string, plus its length
	str   bool
	lv    []BidiLevel
	rlv   []BidiLevel // scratch of Runs
	ord   []int
}

// ResolveBidi resolves text with a new [Bidi]. For repeated use, reuse one
// Bidi.
func ResolveBidi(text string, dir BidiDirection) *Bidi {
	b := new(Bidi)
	b.ResolveString(text, dir)
	return b
}

// ResolveString resolves text, replacing any earlier result. An empty text
// has no paragraphs.
func (b *Bidi) ResolveString(text string, dir BidiDirection) {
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
	b.str = true
	b.r.Resolve(b.runes, bidi.Direction(dir))
}

// ResolveRunes resolves text, replacing any earlier result. The Bidi keeps
// no reference to text after the call returns that outlives the next
// Resolve call, but text must not change while levels are read from it.
func (b *Bidi) ResolveRunes(text []rune, dir BidiDirection) {
	b.str = false
	b.r.Resolve(text, bidi.Direction(dir))
}

// Len returns the number of runes of the resolved text.
func (b *Bidi) Len() int { return len(b.r.Text()) }

// ByteOffset returns the byte offset in the resolved string of rune i. It
// returns i itself when the text was given as runes, and clamps i to the
// text.
func (b *Bidi) ByteOffset(i int) int {
	if !b.str {
		return i
	}
	return b.offs[max(0, min(i, len(b.offs)-1))]
}

// Paragraphs returns the paragraphs of the text in order. The result is
// valid until the next resolve.
func (b *Bidi) Paragraphs() []BidiParagraph { return b.r.Paragraphs() }

// ParagraphLevel returns the level of the first paragraph, or 0 for an empty
// text.
func (b *Bidi) ParagraphLevel() BidiLevel {
	if ps := b.r.Paragraphs(); len(ps) > 0 {
		return ps[0].Level
	}
	return 0
}

// Levels returns the level of every rune with the text taken as a single
// line: rule L1 applies, so trailing white space and isolate controls, and
// anything before a separator, sit at their paragraph's level. Characters
// that rule X9 removes have the level [BidiRemoved]. The slice is valid until
// the next call to Levels or LineLevels.
func (b *Bidi) Levels() []BidiLevel {
	b.lv = b.r.LineLevels(b.lv, 0, b.Len())
	return b.lv
}

// LineLevels returns the levels of the line [start, end) of the text after
// rule L1, appended to dst[:0]. start and end are clamped to the text, and a
// line should lie within one paragraph.
func (b *Bidi) LineLevels(dst []BidiLevel, start, end int) []BidiLevel {
	return b.r.LineLevels(dst, start, end)
}

// VisualOrder returns the indices of the runes of the line [start, end) in
// visual order, left to right, after rules L1 and L2, appended to dst[:0].
// Characters that rule X9 removes are left out. start and end are clamped to
// the text.
func (b *Bidi) VisualOrder(dst []int, start, end int) []int {
	return b.r.VisualOrder(dst, start, end)
}

// BidiRun is a run of runes of one level that are contiguous in the text:
// the rune range [Start, End) at Level. The range may contain characters
// that rule X9 removes.
type BidiRun struct {
	Start, End int
	Level      BidiLevel
}

// RTL reports whether the run reads right to left.
func (r BidiRun) RTL() bool { return r.Level&1 == 1 }

// Runs yields the runs of the line [start, end) in visual order, left to
// right. Each run lies at one level, and its runes are contiguous in the
// text (apart from removed characters); a right-to-left run is displayed
// backwards. start and end are clamped to the text.
func (b *Bidi) Runs(start, end int) iter.Seq[BidiRun] {
	return func(yield func(BidiRun) bool) {
		b.rlv = b.r.LineLevels(b.rlv, start, end)
		b.ord = b.r.VisualOrder(b.ord, start, end)
		if len(b.ord) == 0 {
			return
		}
		start = max(0, min(start, b.Len()))
		level := func(i int) BidiLevel { return b.rlv[i-start] }
		// contiguous reports whether only removed characters lie strictly
		// between logical indices a < b.
		contiguous := func(a, c int) bool {
			for k := a + 1; k < c; k++ {
				if level(k) != BidiRemoved {
					return false
				}
			}
			return true
		}
		first := 0
		for i := 1; i <= len(b.ord); i++ {
			if i < len(b.ord) {
				prev, cur := b.ord[i-1], b.ord[i]
				if level(cur) == level(prev) {
					if prev < cur && contiguous(prev, cur) && !(level(cur)&1 == 1) {
						continue
					}
					if prev > cur && contiguous(cur, prev) && level(cur)&1 == 1 {
						continue
					}
				}
			}
			lo, hi := b.ord[first], b.ord[first]
			for _, k := range b.ord[first:i] {
				lo, hi = min(lo, k), max(hi, k)
			}
			if !yield(BidiRun{lo, hi + 1, level(b.ord[first])}) {
				return
			}
			first = i
		}
	}
}

// BidiMirror returns the mirrored counterpart of r (UAX #9 rule L4,
// Bidi_Mirroring_Glyph): the character to display for r inside a
// right-to-left run, such as ")" for "(". It reports false when r has none.
func BidiMirror(r rune) (rune, bool) { return ucd.Mirror(r) }
