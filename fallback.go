package onefont

import (
	"iter"
	"sync"

	"recursiveai.org/go/onefont/internal/segment"
	"recursiveai.org/go/onefont/internal/ucd"
)

// FontRun is a stretch of text drawn with one font of a chain: the byte range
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
// use them with (a *Face and an *Instance are immutable). The runs say which
// font to use for which text; [FallbackChain.ShapeRuns] shapes them, and
// [Shaper.ShapeText] adds bidi.
type FallbackChain struct {
	fonts []Font
	seg   segment.Segmenter
	cuts  []int

	noShortcut bool // tests: always take the general path

	emoji bool   // WithEmojiPresentation
	color []bool // per font: has colour glyphs; set with emoji
}

// NewFallbackChain returns a chain over fonts, in order of preference. The
// slice is copied.
func NewFallbackChain(fonts ...Font) *FallbackChain {
	return &FallbackChain{fonts: append([]Font(nil), fonts...)}
}

// WithEmojiPresentation returns a copy of the chain that draws emoji the way
// a browser does. A cluster is an emoji sequence when it holds a variation
// selector 16 (U+FE0F), a combining enclosing keycap (U+20E3), a zero width
// joiner after a pictograph, an emoji modifier (U+1F3FB to U+1F3FF), a tag
// character (U+E0020 to U+E007F) after a pictograph (a tag sequence, such as
// the flag of England) or a pair of regional indicators (a flag). Such a cluster takes the first font that
// covers its first code point and has colour glyphs (a CBDT, COLR, sbix or
// SVG table), even when an earlier font covers the first code point too, as
// the digit of a keycap or the heart of an emoji-style heart does; when no
// colour font covers it the usual rule applies. Clusters that are not emoji
// sequences, and those with the text variation selector (U+FE0E), follow the
// usual rule. The default chain does not do this: its rule is the plain
// first covering font.
func (c *FallbackChain) WithEmojiPresentation() *FallbackChain {
	n := NewFallbackChain(c.fonts...)
	n.emoji = true
	n.color = make([]bool, len(n.fonts))
	for i, f := range n.fonts {
		n.color[i] = hasColorGlyphs(f)
	}
	return n
}

// hasColorGlyphs reports whether f is a face or instance with a table of
// colour glyphs.
func hasColorGlyphs(f Font) bool {
	if f == nil {
		return false
	}
	face, _ := f.shapeFont()
	if face == nil {
		return false
	}
	for _, t := range [...]string{"CBDT", "COLR", "sbix", "SVG "} {
		if face.HasTable(MakeTag(t)) {
			return true
		}
	}
	return false
}

// isEmojiSequence reports whether the cluster is one of the sequences that
// ask for emoji presentation; see WithEmojiPresentation.
func isEmojiSequence(cl []rune) bool {
	if len(cl) < 2 {
		return false
	}
	for _, r := range cl {
		if r == 0xFE0E {
			return false
		}
	}
	ri := 0
	for i, r := range cl {
		switch {
		case r == 0xFE0F, r == 0x20E3, r >= 0x1F3FB && r <= 0x1F3FF:
			return true
		case r == 0x200D && i > 0 && ucd.ExtendedPictographic(cl[i-1]):
			return true
		case r >= 0xE0020 && r <= 0xE007F && ucd.ExtendedPictographic(cl[0]):
			return true
		case r >= 0x1F1E6 && r <= 0x1F1FF:
			ri++
		}
	}
	return ri >= 2
}

// Len returns the number of fonts in the chain.
func (c *FallbackChain) Len() int { return len(c.fonts) }

// Font returns font i of the chain, or nil when i is out of range.
func (c *FallbackChain) Font(i int) Font {
	if i < 0 || i >= len(c.fonts) {
		return nil
	}
	return c.fonts[i]
}

// AppendRuns appends to dst the runs of text, with byte offsets, and returns
// the extended slice. The runs tile the text in order and none is empty.
func (c *FallbackChain) AppendRuns(dst []FontRun, text string) []FontRun {
	if len(c.fonts) == 0 || len(text) == 0 {
		return dst
	}
	if len(text) < segment.MaxText && !c.noShortcut {
		if len(c.fonts) == 1 {
			// Every cluster takes the only font, covered or not.
			return append(dst, FontRun{0, len(text), 0})
		}
		if isASCII(text) {
			return c.appendRunsASCII(dst, text)
		}
	}
	runes, offs := c.seg.Decode(text)
	base := len(dst)
	dst = c.appendRuns(dst, runes)
	for i := base; i < len(dst); i++ {
		dst[i].Start, dst[i].End = offs[dst[i].Start], offs[dst[i].End]
	}
	return dst
}

// appendRunsASCII is AppendRuns for ASCII text, where every character is a
// grapheme cluster of its own except a carriage return with the line feed
// after it (UAX #29, GB3), and no cluster is an emoji sequence.
func (c *FallbackChain) appendRunsASCII(dst []FontRun, text string) []FontRun {
	base := len(dst)
	for i := 0; i < len(text); {
		r := rune(text[i])
		end := i + 1
		if r == '\r' && end < len(text) && text[end] == '\n' {
			end++
		}
		var font int
		if len(dst) > base && isInvisible(r) {
			font = dst[len(dst)-1].Font
		} else {
			font = c.choose(r)
		}
		if n := len(dst); n > base && dst[n-1].Font == font {
			dst[n-1].End = end
		} else {
			dst = append(dst, FontRun{i, end, font})
		}
		i = end
	}
	return dst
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
			if c.emoji && isEmojiSequence(text[start:end]) {
				for i, f := range c.fonts {
					if c.color[i] && f.GlyphIndex(text[start]) != 0 {
						font = i
						break
					}
				}
			}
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
		if len(c.fonts) == 1 && len(text) > 0 && len(text) < segment.MaxText && !c.noShortcut {
			yield(FontRun{0, len(text), 0})
			return
		}
		sc, _ := runScratchPool.Get().(*runScratch)
		if sc == nil {
			sc = new(runScratch)
		}
		sc.chain.fonts, sc.chain.emoji, sc.chain.color, sc.chain.noShortcut = c.fonts, c.emoji, c.color, c.noShortcut
		sc.runs = sc.chain.AppendRuns(sc.runs[:0], text)
		defer func() {
			// Keep the buffers, not what the chain refers to.
			sc.chain.fonts, sc.chain.color = nil, nil
			runScratchPool.Put(sc)
		}()
		for _, r := range sc.runs {
			if !yield(r) {
				return
			}
		}
	}
}

// runScratch is the working state one Runs iteration uses: pooled, so
// iterating allocates nothing once the buffers have grown.
type runScratch struct {
	chain FallbackChain
	runs  []FontRun
}

var runScratchPool sync.Pool

// FontRuns splits text over fonts with a new chain; see FallbackChain for the
// rule. Offsets are bytes.
func FontRuns(text string, fonts ...Font) iter.Seq[FontRun] {
	return NewFallbackChain(fonts...).Runs(text)
}
