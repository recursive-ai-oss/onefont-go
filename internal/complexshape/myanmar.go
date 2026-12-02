package complexshape

import (
	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
)

// Myanmar is the shaper for Myanmar script, following Microsoft's
// "Developing OpenType Fonts for Myanmar Script". Prepare normalises and adds
// dotted circles to clusters with no valid base. After locl and ccmp a pause
// reorders each cluster as the document's "Reordering characters" says: the
// kinzi goes after the base, the medial ra and the pre-base vowels before it,
// and an anusvara that follows below-base vowels goes in front of them. Then
// rphf, pref, blwf and pstf run in turn, then the presentation features and
// the positioning features over the whole run.
type Myanmar struct {
	shaping.Default
	scratch
	permuter
	an  shapeprep.MyanmarAnalyzer
	pre []int
	res []int
}

// NewMyanmar returns the Myanmar shaper.
func NewMyanmar() shaping.Shaper { return &Myanmar{} }

// Features adds the Myanmar feature order.
func (m *Myanmar) Features(pb *otlayout.PlanBuilder, c *shaping.Context) {
	tag := otlayout.TagOf
	pb.EnableFeature(tag("locl"))
	pb.EnableFeature(tag("ccmp"))
	pb.AddPause(otlayout.GSUB, m.pauseReorder)
	for _, f := range [...]string{"rphf", "pref", "blwf", "pstf"} {
		pb.AddFeature(tag(f), otlayout.FeatureManualZWJ, 1)
		pb.AddPause(otlayout.GSUB, nil)
	}
	for _, f := range [...]string{"pres", "abvs", "blws", "psts", "calt", "clig", "rclt", "liga", "rlig",
		"curs", "kern", "dist", "mark", "mkmk", "abvm", "blwm"} {
		pb.EnableFeature(tag(f))
	}
}

// Prepare normalises and adds dotted circles.
func (m *Myanmar) Prepare(c *shaping.Context, t *shaping.Text) {
	m.Default.Prepare(c, t)
	_, _, sylls := m.an.Analyze(t.Runes)
	m.insertDottedCircles(c, t, sylls)
}

// Setup numbers the clusters.
func (m *Myanmar) Setup(c *shaping.Context, plan *otlayout.Plan, b *otlayout.Buffer) {
	_, _, sylls := m.an.Analyze(m.glyphText(b))
	for n, y := range sylls {
		for i := y.Start; i < y.End; i++ {
			b.Syllable[i] = syllableNumber(n)
		}
	}
}

func (m *Myanmar) pauseReorder(b *otlayout.Buffer) {
	forSyllables(b, func(s, e int) {
		if e-s > 1 {
			m.reorder(b, s, e)
		}
	})
}

func (m *Myanmar) reorder(b *otlayout.Buffer, s, e int) {
	cat := func(i int) shapeprep.MyanmarCat {
		c, _ := shapeprep.MyanmarCategory(rune(b.Cp[i]))
		return c
	}
	switch cat(s) {
	case shapeprep.MyanmarConsonant, shapeprep.MyanmarWa, shapeprep.MyanmarKinziBase, shapeprep.MyanmarIndVowel,
		shapeprep.MyanmarDigit, shapeprep.MyanmarPlaceholder:
	default:
		return
	}
	// The kinzi is the three glyphs ra or nga, asat, virama at the start.
	base, kinzi := s, 0
	if e-s >= 4 && cat(s) == shapeprep.MyanmarKinziBase && cat(s+1) == shapeprep.MyanmarAsat && cat(s+2) == shapeprep.MyanmarHalant {
		base, kinzi = s+3, 3
	}
	m.pre = m.pre[:0]
	medialRa := -1
	for i := base + 1; i < e; i++ {
		switch cat(i) {
		case shapeprep.MyanmarVPre:
			m.pre = append(m.pre, i)
		case shapeprep.MyanmarMedialRa:
			if medialRa < 0 {
				medialRa = i
			}
		}
	}
	res := m.res[:0]
	res = append(res, m.pre...)
	if medialRa >= 0 {
		res = append(res, medialRa)
	}
	res = append(res, base)
	for i := s; i < s+kinzi; i++ {
		res = append(res, i)
	}
	tail := len(res)
	for i := base + 1; i < e; i++ {
		if cat(i) == shapeprep.MyanmarVPre || i == medialRa {
			continue
		}
		res = append(res, i)
	}
	// An anusvara after below-base vowels goes in front of them.
	for i := tail; i < len(res); i++ {
		if cat(res[i]) != shapeprep.MyanmarAnusvara {
			continue
		}
		j := i
		for j > tail && cat(res[j-1]) == shapeprep.MyanmarVBelow {
			j--
		}
		if j < i {
			v := res[i]
			copy(res[j+1:i+1], res[j:i])
			res[j] = v
		}
	}
	m.res = res
	// A cluster that did not move keeps the clusters of its characters;
	// one that did is kept whole.
	if m.permuter.apply(b, s, res) {
		b.MergeClusters(s, e)
	}
}
