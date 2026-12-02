package onefont

import "iter"

// ShapeRuns shapes text with the chain: it splits the text into runs by
// font, as [FallbackChain.Runs] does, and shapes each run with its own font
// using s and opts. It yields every run with its glyphs. Clusters are byte
// offsets into text, not into the run, so the runs line up with the text;
// so are the origins when [WithOrigins] is given.
//
// Script and direction are worked out for each run from its own text unless
// the options fix them; the language and features apply to every run. A font
// of the chain that is not a [ShapeFont] (for instance a custom
// [GlyphMapper]) cannot shape: its runs are yielded with a nil Run. The
// Run is reused between iterations, so copy what you keep.
//
// The chain's scratch buffers and s are used while the iteration runs, so
// neither may be used elsewhere at the same time.
func (c *FallbackChain) ShapeRuns(s *Shaper, text string, opts ...ShapeOption) iter.Seq2[FontRun, *Run] {
	return func(yield func(FontRun, *Run) bool) {
		runs := c.AppendRuns(nil, text)
		var run Run
		for _, fr := range runs {
			font, _ := c.Font(fr.Font).(ShapeFont)
			if font == nil {
				if !yield(fr, nil) {
					return
				}
				continue
			}
			if err := s.Shape(&run, text[fr.Start:fr.End], font, opts...); err != nil {
				if !yield(fr, nil) {
					return
				}
				continue
			}
			for i := range run.Clusters {
				run.Clusters[i] += fr.Start
			}
			for i := range run.Origins {
				run.Origins[i] += fr.Start
			}
			if !yield(fr, &run) {
				return
			}
		}
	}
}
