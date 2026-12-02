package complexshape

import (
	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
)

// Tibetan shapes Tibetan script. Microsoft's Tibetan page now defers to the
// Universal Shaping Engine, whose standard features it follows here: the
// default feature set plus the presentation (abvs, blws, pres, psts) and
// above/below-base mark (abvm, blwm) features, with no reordering, since a
// Tibetan stack is written in the order it is drawn. Marks and subjoined
// letters with no base get a dotted circle ("Cluster analysis" in the page).
type Tibetan struct {
	shaping.Default
	scratch
	an shapeprep.TibetanAnalyzer
}

// NewTibetan returns the Tibetan shaper.
func NewTibetan() shaping.Shaper { return &Tibetan{} }

// Features adds the default features and then the Tibetan presentation and
// mark positioning features.
func (t *Tibetan) Features(pb *otlayout.PlanBuilder, c *shaping.Context) {
	pb.AddDefaultFeatures(c.Dir)
	for _, f := range [...]string{"abvs", "blws", "pres", "psts", "abvm", "blwm"} {
		pb.EnableFeature(otlayout.TagOf(f))
	}
}

// Prepare normalises and adds a dotted circle before every cluster that has
// no base.
func (t *Tibetan) Prepare(c *shaping.Context, tx *shaping.Text) {
	t.Default.Prepare(c, tx)
	_, _, sylls := t.an.Analyze(tx.Runes)
	t.insertDottedCircles(c, tx, sylls)
}
