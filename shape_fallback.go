package onefont

import (
	"fmt"
	"iter"

	"recursiveai.org/go/onefont/internal/otlayout"
)

// ShapedRun is a stretch of a text shaped with one font of a
// [FallbackChain]: what [FallbackChain.ShapeRuns], [Shaper.ShapeText] and
// [ShapeText] yield.
type ShapedRun struct {
	// Start and End are the byte range of the run in the text.
	Start, End int
	// Font is the index in the chain of the font the run was shaped with.
	Font int
	// Level is the bidi embedding level of the run. [Shaper.ShapeText] sets
	// it to the resolved level; [FallbackChain.ShapeRuns] resolves no bidi
	// and sets 0 for a run shaped left to right and 1 for one shaped right to
	// left.
	Level BidiLevel
	// Run holds the glyphs, with clusters and origins as byte offsets into
	// the whole text. It is never nil when the error yielded with the
	// ShapedRun is nil. The Run is reused between iterations, so copy what you
	// keep.
	Run *Run
}

// ShapeRuns shapes text with the chain: it splits the text into runs by
// font, as [FallbackChain.Runs] does, and shapes each run with its own font
// using s and opts, in text order. Every run is yielded with its glyphs.
// Clusters are byte offsets into text, not into the run, so the runs line up
// with the text; so are the origins when [WithOrigins] is given.
//
// ShapeRuns resolves no bidi: the direction of a run comes from [WithDirection]
// or, by default, from the run's own first strong character, and the runs
// stay in text order. [Shaper.ShapeText] is the call for mixed-direction
// text. Script is worked out for each run from its own text unless
// [WithScript] fixes it; language and features apply to every run.
//
// A run that cannot be shaped, because its chain entry is nil or the text is
// too long, is yielded with a nil Run and an error that wraps
// [ErrInvalidArgument] or [ErrLimit], and the iteration ends. A non-empty text
// shaped over a chain with no fonts yields that error once.
//
// The Run is reused between iterations, so copy what you keep. The Run, the
// pieces and the splitting state are s's own buffers, so a warm Shaper
// iterating a text allocates nothing; s is in use while the iteration runs
// and must not be used elsewhere at the same time. The chain is only read.
func (c *FallbackChain) ShapeRuns(s *Shaper, text string, opts ...ShapeOption) iter.Seq2[ShapedRun, error] {
	return func(yield func(ShapedRun, error) bool) {
		if len(text) == 0 {
			return
		}
		if c == nil || len(c.fonts) == 0 {
			yield(ShapedRun{}, errEmptyChain)
			return
		}
		if s.glyphFn == nil {
			s.init()
		}
		if len(text) > maxShapeText {
			yield(ShapedRun{}, fmt.Errorf("%w: text of %d bytes is longer than %d", ErrLimit, len(text), maxShapeText))
			return
		}
		s.params = shapeParams{features: s.params.features[:0]}
		for _, o := range opts {
			o(&s.params)
		}
		base, carried := s.params.dir, s.params.carried
		nfeat := len(s.params.features)
		// The Shaper's scratch chain and buffers do the splitting and hold the
		// run, so the chain is only read and a steady-state call allocates
		// nothing.
		cs := &s.chain
		cs.fonts, cs.emoji, cs.color = c.fonts, c.emoji, c.color
		run := &s.run
		s.pool = otlayout.Pool{}
		s.pieces = cs.AppendRuns(s.pieces[:0], text)
		for k := range s.pieces {
			fr := s.pieces[k]
			font := c.Font(fr.Font)
			if font == nil {
				yield(ShapedRun{Start: fr.Start, End: fr.End, Font: fr.Font},
					fmt.Errorf("%w: font %d of the fallback chain is nil", ErrInvalidArgument, fr.Font))
				return
			}
			s.params.features = s.params.features[:nfeat]
			s.params.dir, s.params.carried = base, carried
			s.params.rangeBase = fr.Start
			s.buf.Pool = &s.pool
			if err := s.shapeWithParams(run, text[fr.Start:fr.End], font); err != nil {
				yield(ShapedRun{Start: fr.Start, End: fr.End, Font: fr.Font}, err)
				return
			}
			offsetRun(run, fr.Start)
			level := BidiLevel(0)
			if run.Direction == DirectionRTL {
				level = 1
			}
			if !yield(ShapedRun{fr.Start, fr.End, fr.Font, level, run}, nil) {
				return
			}
		}
	}
}

var errEmptyChain = fmt.Errorf("%w: the fallback chain has no fonts", ErrInvalidArgument)

// offsetRun adds off to the clusters and origins of run.
func offsetRun(run *Run, off int) {
	for i := range run.Clusters {
		run.Clusters[i] += off
	}
	for i := range run.Origins {
		run.Origins[i] += off
	}
}

// ShapeText shapes a text of any mix of directions and scripts over a
// fallback chain, and yields the runs in visual order. It resolves the
// bidirectional algorithm (UAX #9) for each paragraph of text, takes the
// paragraph as one line, splits every bidi run by font as
// [FallbackChain.Runs] does, and shapes each piece with its own font in the
// direction of its level. Paragraphs come in text order; within a paragraph
// the runs come left to right as they are displayed, so a right-to-left bidi
// run yields its pieces from the end of the text towards its start, each
// piece with its glyphs in display order.
//
// The base direction of the paragraphs is that of [WithDirection]:
// [DirectionAuto], the default, takes each paragraph's from its first strong
// character, as [Bidi.Resolve] does. A run is always shaped in the direction
// of its level, whatever the option says. Script is worked out for each
// piece from its own text unless [WithScript] fixes it; language, features
// and [WithOrigins] apply to every piece. Mirroring of paired characters in
// right-to-left runs is left to the font's rtlm and the like; see
// [BidiMirror] to map characters yourself.
//
// ShapedRun.Start and End, and the clusters and origins of the Run, are byte
// offsets into text. To lay text out in lines, break it first
// ([Segmenter.AppendLineBreaks]), and call ShapeText for each line: the
// line's own bidi resolution is then what the reader sees. The Run is reused
// between iterations, so copy what you keep.
//
// An empty text yields nothing. A chain with no fonts, a nil chain entry that
// a piece needs, or a text longer than 1 GiB yields one error wrapping
// [ErrInvalidArgument] or [ErrLimit] and ends the iteration. The Shaper is
// used while the iteration runs, so it must not be used elsewhere at the same
// time. The chain is only read, so one chain may serve several goroutines,
// each with its own Shaper.
func (s *Shaper) ShapeText(text string, chain *FallbackChain, opts ...ShapeOption) iter.Seq2[ShapedRun, error] {
	// Kept small enough to inline, so that the iterator and the loop body
	// stay on the caller's stack: a warm Shaper allocates nothing.
	return func(yield func(ShapedRun, error) bool) { s.shapeText(text, chain, opts, yield) }
}

func (s *Shaper) shapeText(text string, chain *FallbackChain, opts []ShapeOption, yield func(ShapedRun, error) bool) {
	if len(text) == 0 {
		return
	}
	if chain == nil || len(chain.fonts) == 0 {
		yield(ShapedRun{}, errEmptyChain)
		return
	}
	if len(text) > maxShapeText {
		yield(ShapedRun{}, fmt.Errorf("%w: text of %d bytes is longer than %d", ErrLimit, len(text), maxShapeText))
		return
	}
	if s.glyphFn == nil {
		s.init()
	}
	s.params = shapeParams{features: s.params.features[:0]}
	for _, o := range opts {
		o(&s.params)
	}
	base, carried := s.params.dir, s.params.carried
	s.bidi.Resolve(text, base)
	// The Shaper's own scratch chain does the splitting, so the caller's
	// chain is only read.
	cs := &s.chain
	cs.fonts, cs.emoji, cs.color = chain.fonts, chain.emoji, chain.color
	run := &s.run
	s.pool = otlayout.Pool{}
	pieces := s.pieces
	defer func() { s.pieces = pieces[:0] }()
	for _, para := range s.bidi.Paragraphs() {
		for br := range s.bidi.Runs(para.Start, para.End) {
			pieces = cs.AppendRuns(pieces[:0], text[br.Start:br.End])
			for k := range pieces {
				fr := pieces[k]
				if br.RTL() {
					// A right-to-left run is displayed backwards.
					fr = pieces[len(pieces)-1-k]
				}
				fr.Start += br.Start
				fr.End += br.Start
				font := chain.Font(fr.Font)
				if font == nil {
					yield(ShapedRun{Start: fr.Start, End: fr.End, Font: fr.Font},
						fmt.Errorf("%w: font %d of the fallback chain is nil", ErrInvalidArgument, fr.Font))
					return
				}
				s.params.dir, s.params.carried = DirectionLTR, carried
				s.params.rangeBase = fr.Start
				s.buf.Pool = &s.pool
				if br.RTL() {
					s.params.dir = DirectionRTL
				}
				if err := s.shapeWithParams(run, text[fr.Start:fr.End], font); err != nil {
					yield(ShapedRun{Start: fr.Start, End: fr.End, Font: fr.Font}, err)
					return
				}
				offsetRun(run, fr.Start)
				if !yield(ShapedRun{fr.Start, fr.End, fr.Font, br.Level, run}, nil) {
					return
				}
			}
		}
	}
}

// ShapeText is [Shaper.ShapeText] on a pooled Shaper: it shapes text over
// chain with bidi and per-cluster fallback and yields the runs in visual
// order. To shape many texts without allocating, keep a Shaper and call its
// method.
func ShapeText(text string, chain *FallbackChain, opts ...ShapeOption) iter.Seq2[ShapedRun, error] {
	return func(yield func(ShapedRun, error) bool) {
		s := shaperPool.Get().(*Shaper)
		defer shaperPool.Put(s)
		for r, err := range s.ShapeText(text, chain, opts...) {
			if !yield(r, err) {
				return
			}
		}
	}
}
