package onefont

import (
	"iter"

	"recursiveai.org/go/onefont/internal/segment"
)

// GlyphMapper is what a fallback chain asks of a font: the glyph for a code
// point, with 0 meaning the font has none. *Face implements it; so can any
// other font-like value, such as a variable-font instance.
type GlyphMapper interface {
	GlyphIndex(r rune) GlyphID
}

// FontRun is a stretch of text drawn with one font of a chain: the range
// [Start, End) and the index of the chosen font in the chain.
type FontRun struct {
	Start, End int
	Font       int
}

// FallbackChain chooses a font per grapheme cluster from an ordered list of
// fonts, so that text mixing scripts and symbols can be split into runs that
// each use one font.
//
// The rule, for each extended grapheme cluster (UAX #29, Unicode 17.0.0):
//   - a font covers the cluster when its cmap maps the cluster's first code
//     point to a glyph other than 0; the rest of the cluster is not asked;
//   - the first covering font wins; when none covers it, font 0 is used and
//     draws its missing-glyph box;
//   - an invisible cluster (one whose first code point is a control, soft
//     hyphen, zero width or direction format character, line or paragraph
//     separator, joiner, isolate or byte order mark) takes the font of the
//     cluster before it, whatever the fonts cover; at the start of the text it
//     is treated like any other cluster;
//   - neighbouring clusters with the same font merge into one run.
//
// A chain with no fonts, or a nil entry, is allowed: a nil font covers
// nothing, and a chain with no fonts yields no runs. Invalid UTF-8 decodes to
// one U+FFFD per invalid byte.
//
// A FallbackChain keeps scratch buffers between calls and is not safe for
// concurrent use; the fonts themselves must be safe for the concurrency you
// use them with (a *Face is immutable). Shaping each run with its own font is
// left to the caller: the runs say which font to use for which text.
type FallbackChain struct {
	fonts []GlyphMapper
	seg   segment.Segmenter
	cuts  []int
}

// NewFallbackChain returns a chain over fonts, in order of preference. The
// slice is copied.
func NewFallbackChain(fonts ...GlyphMapper) *FallbackChain {
	return &FallbackChain{fonts: append([]GlyphMapper(nil), fonts...)}
}

// Len returns the number of fonts in the chain.
func (c *FallbackChain) Len() int { return len(c.fonts) }

// Font returns font i of the chain, or nil when i is out of range.
func (c *FallbackChain) Font(i int) GlyphMapper {
	if i < 0 || i >= len(c.fonts) {
		return nil
	}
	return c.fonts[i]
}

// AppendRuns appends to dst the runs of text, with byte offsets, and returns
// the extended slice. The runs tile the text in order and none is empty.
func (c *FallbackChain) AppendRuns(dst []FontRun, text string) []FontRun {
	if len(c.fonts) == 0 {
		return dst
	}
	runes, offs := c.seg.Decode(text)
	base := len(dst)
	dst = c.appendRuns(dst, runes)
	for i := base; i < len(dst); i++ {
		dst[i].Start, dst[i].End = offs[dst[i].Start], offs[dst[i].End]
	}
	return dst
}

// AppendRunsRunes is AppendRuns for runes, with rune indices.
func (c *FallbackChain) AppendRunsRunes(dst []FontRun, text []rune) []FontRun {
	if len(c.fonts) == 0 {
		return dst
	}
	return c.appendRuns(dst, text)
}

func (c *FallbackChain) appendRuns(dst []FontRun, text []rune) []FontRun {
	c.cuts = c.seg.Graphemes(c.cuts[:0], text)
	base := len(dst)
	for i := 1; i < len(c.cuts); i++ {
		start, end := c.cuts[i-1], c.cuts[i]
		var font int
		if len(dst) > base && isInvisible(text[start]) {
			font = dst[len(dst)-1].Font
		} else {
			font = c.choose(text[start])
		}
		if n := len(dst); n > base && dst[n-1].Font == font {
			dst[n-1].End = end
		} else {
			dst = append(dst, FontRun{start, end, font})
		}
	}
	return dst
}

// choose returns the first font that has a glyph for r, or 0.
func (c *FallbackChain) choose(r rune) int {
	for i, f := range c.fonts {
		if f != nil && f.GlyphIndex(r) != 0 {
			return i
		}
	}
	return 0
}

// isInvisible reports whether a cluster starting with r has no glyph of its
// own and so follows the cluster before it.
func isInvisible(r rune) bool {
	switch {
	case r <= 0x1F, r >= 0x7F && r <= 0x9F, r == 0xAD, r == 0x61C,
		r >= 0x200B && r <= 0x200F, r >= 0x2028 && r <= 0x202E,
		r >= 0x2060 && r <= 0x2064, r >= 0x2066 && r <= 0x206F, r == 0xFEFF:
		return true
	}
	return false
}

// Runs yields the runs of text with byte offsets. It uses a scratch chain
// state of its own, so it is safe to call from several goroutines on the
// same chain.
func (c *FallbackChain) Runs(text string) iter.Seq[FontRun] {
	return func(yield func(FontRun) bool) {
		tmp := FallbackChain{fonts: c.fonts}
		for _, r := range tmp.AppendRuns(nil, text) {
			if !yield(r) {
				return
			}
		}
	}
}

// FontRuns splits text over fonts with a new chain; see FallbackChain for the
// rule. Offsets are bytes.
func FontRuns(text string, fonts ...GlyphMapper) iter.Seq[FontRun] {
	return NewFallbackChain(fonts...).Runs(text)
}
