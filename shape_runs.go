package onefont

import (
	"iter"

	"recursiveai.org/go/onefont/internal/otlayout"
)

// TextRun is a stretch of a text, text[Start:End] in bytes, shaped in one
// direction. A layout engine cuts a paragraph into runs of one direction
// (bidi levels) and one font, and shapes each on its own.
type TextRun struct {
	Start, End int
	// Direction is the direction the run is shaped in. It wins over
	// [WithDirection]. With [DirectionAuto] the option applies, and without
	// the option the run's own first strong character decides.
	Direction Direction
}

// ShapeRuns shapes text as the given runs, in order, each on its own: only
// the run's characters take part, so nothing substitutes or kerns across two
// runs, and the run is shaped in its own direction. It yields every run with
// its glyphs, the way a paragraph layout shapes a paragraph one run after the
// other. The Run is reused between iterations, so copy what you keep.
//
// Clusters and, with [WithOrigins], origins are byte offsets into text, not
// into the run, so the glyphs of all runs line up with the one text.
//
// The script of a run is that of its first character that has a script of
// its own. A run without one (digits, spaces and punctuation after Arabic
// text) takes the script of the run before it, so that it is shaped like
// its neighbours; the first run takes the one [WithDefaultScript] names, or
// none. [WithScript] instead fixes the script of every run and nothing is
// carried. Language and features apply to every run. [WithDirection] sets
// the direction of the runs whose Direction is [DirectionAuto].
//
// Each run is yielded as a [ShapedRun], as [FallbackChain.ShapeRuns] does,
// with Start and End the clamped bounds, Font 0, Level 0 or 1 by the
// direction the run was shaped in, and Run never nil when the error is nil. A
// nil font, or a text longer than 1 GiB, yields one non-nil error wrapping
// [ErrInvalidArgument] or [ErrLimit] and ends the iteration.
//
// Bounds that fall outside the text are clamped to it, and a run whose End is
// before its Start is empty; a bound inside a character shapes the
// invalid bytes as U+FFFD, as [Shape] does. The runs need not tile the text.
// The Shaper is used while the iteration runs, so it must not be used
// elsewhere at the same time.
func (s *Shaper) ShapeRuns(text string, font Font, runs []TextRun, opts ...ShapeOption) iter.Seq2[ShapedRun, error] {
	return func(yield func(ShapedRun, error) bool) {
		if s.glyphFn == nil {
			s.init()
		}
		s.params = shapeParams{features: s.params.features[:0]}
		for _, o := range opts {
			o(&s.params)
		}
		fixed := s.params.script != ""
		carried, optDir := s.params.carried, s.params.dir
		var run Run
		s.pool = otlayout.Pool{}
		for _, tr := range runs {
			s.buf.Pool = &s.pool
			start := min(max(tr.Start, 0), len(text))
			end := min(max(tr.End, start), len(text))
			s.params.dir, s.params.carried = optDir, carried
			s.params.rangeBase = start
			if tr.Direction != DirectionAuto {
				s.params.dir = tr.Direction
			}
			if err := s.shapeWithParams(&run, text[start:end], font); err != nil {
				yield(ShapedRun{Start: start, End: end}, err)
				return
			}
			for i := range run.Clusters {
				run.Clusters[i] += start
			}
			for i := range run.Origins {
				run.Origins[i] += start
			}
			if run.Script != "Zyyy" && !fixed {
				carried = run.Script
			}
			level := BidiLevel(0)
			if run.Direction == DirectionRTL {
				level = 1
			}
			if !yield(ShapedRun{Start: start, End: end, Level: level, Run: &run}, nil) {
				return
			}
		}
	}
}
