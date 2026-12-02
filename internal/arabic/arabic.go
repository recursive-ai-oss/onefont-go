// Package arabic is the shaper for Arabic, Syriac, N'Ko and the other
// scripts whose letters join into cursive words (Mongolian, Mandaic,
// Manichaean, Psalter Pahlavi, Sogdian, Adlam, Hanifi Rohingya and more).
//
// It follows Microsoft's "Developing OpenType Fonts for Arabic Script" and
// "... for Syriac Script" pages and Unicode Standard chapter 9 (joining
// types and the joining rules). Each letter takes the contextual form its
// neighbours call for (isol, init, medi, fina, and the Syriac fin2, fin3 and
// med2); the form features are applied to those letters only, in the stages
// the Arabic page lists:
//
//	stch, ccmp, locl, then the form features, then rlig, then calt, then the rest
//	(liga, clig, mset and so on), then the positioning features.
//
// Marks are put in the order Unicode's Arabic Mark Rendering report (UAX
// #53, "AMTRA") describes, so that the inside-out stacking of the marks
// matches what readers expect.
package arabic

import (
	"slices"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
	"recursiveai.org/go/onefont/internal/ucd"
)

// formTags are the form features in the order the Arabic page applies them.
var formTags = [...]otlayout.Tag{
	otlayout.TagOf("isol"), otlayout.TagOf("fina"), otlayout.TagOf("fin2"), otlayout.TagOf("fin3"),
	otlayout.TagOf("medi"), otlayout.TagOf("med2"), otlayout.TagOf("init"),
}

// formTag returns the feature that selects a joining form, and ok false for
// the forms that select none.
func formTag(f shapeprep.JoinForm) (otlayout.Tag, bool) {
	switch f {
	case shapeprep.FormIsol:
		return formTags[0], true
	case shapeprep.FormFina:
		return formTags[1], true
	case shapeprep.FormFin2:
		return formTags[2], true
	case shapeprep.FormFin3:
		return formTags[3], true
	case shapeprep.FormMedi:
		return formTags[4], true
	case shapeprep.FormMed2:
		return formTags[5], true
	case shapeprep.FormInit:
		return formTags[6], true
	}
	return 0, false
}

// Shaper is the cursive-script shaper.
type Shaper struct {
	shaping.Default
	forms []shapeprep.JoinForm
	text  []rune

	// Work left for stretching abbreviation marks in this run.
	glyphBudget, scanBudget int
}

// New returns a cursive-script shaper.
func New() shaping.Shaper { return &Shaper{} }

// Features adds the cursive feature set. ZWJ is not skipped while matching
// form and ligature lookups, so a joiner can stop a ligature (lam, ZWJ, alef)
// while it still makes both letters join.
func (s *Shaper) Features(pb *otlayout.PlanBuilder, c *shaping.Context) {
	pb.AddFeature(otlayout.TagOf("rvrn"), 0, 1)
	pb.AddPause(otlayout.GSUB, nil)
	// The Syriac abbreviation mark is cut into the pieces of a stretchable
	// bar first; Finish then stretches it over the word.
	pb.AddFeature(tagStch, 0, 1)
	pb.AddPause(otlayout.GSUB, nil)
	if c.Dir == otlayout.RTL {
		pb.EnableFeature(otlayout.TagOf("rtla"))
		pb.EnableFeature(otlayout.TagOf("rtlm"))
	} else {
		pb.EnableFeature(otlayout.TagOf("ltra"))
		pb.EnableFeature(otlayout.TagOf("ltrm"))
	}
	pb.EnableFeature(otlayout.TagOf("ccmp"))
	pb.EnableFeature(otlayout.TagOf("locl"))
	pb.AddPause(otlayout.GSUB, nil)
	for _, t := range formTags {
		pb.AddFeature(t, otlayout.FeaturePerGlyph|otlayout.FeatureManualZWJ, 0)
	}
	pb.AddPause(otlayout.GSUB, nil)
	pb.AddFeature(otlayout.TagOf("rlig"), otlayout.FeatureManualZWJ, 1)
	pb.AddPause(otlayout.GSUB, nil)
	pb.AddFeature(otlayout.TagOf("calt"), otlayout.FeatureManualZWJ, 1)
	pb.AddPause(otlayout.GSUB, nil)
	for _, t := range [...]string{"rclt", "liga", "clig", "mset"} {
		pb.AddFeature(otlayout.TagOf(t), otlayout.FeatureManualZWJ, 1)
	}
	for _, t := range [...]string{"curs", "dist", "kern", "mark", "mkmk"} {
		pb.EnableFeature(otlayout.TagOf(t))
	}
}

var tagStch = otlayout.TagOf("stch")

// Prepare normalises the text, then orders each run of marks by the Arabic
// mark rendering algorithm. N'Ko text that starts with a mark gets a dotted
// circle for the mark to sit on.
func (s *Shaper) Prepare(c *shaping.Context, t *shaping.Text) {
	s.Default.Prepare(c, t)
	reorderMarks(t)
	if c.Script == ucd.Script_Nkoo {
		insertLeadingCircle(c, t)
	}
}

// insertLeadingCircle puts U+25CC before the first character of t, ignoring
// invisible format characters, when that character is a mark and the face
// has the circle. A mark that follows a letter, or a space, needs none.
func insertLeadingCircle(c *shaping.Context, t *shaping.Text) {
	if c.Covers == nil || !c.Covers(0x25CC) {
		return
	}
	for i, r := range t.Runes {
		if shaping.IsDefaultIgnorable(r) {
			continue
		}
		if shaping.IsMark(r) {
			t.Runes = slices.Insert(t.Runes, i, 0x25CC)
			t.Src = slices.Insert(t.Src, i, t.Src[i])
		}
		return
	}
}

// Setup gives every letter the mask of its joining form.
func (s *Shaper) Setup(c *shaping.Context, plan *otlayout.Plan, b *otlayout.Buffer) {
	s.text = s.text[:0]
	for _, cp := range b.Cp {
		s.text = append(s.text, rune(cp))
	}
	s.forms = shapeprep.JoiningForms(s.forms[:0], s.text)
	// A font without fin2, fin3 or med2 lookups for the script shows the plain
	// final form, as the Syriac page asks of fonts that do not distinguish them.
	hasFin2 := otlayout.HasFeature(c.GSUB, formTags[2], c.ScriptTags, c.LangTags)
	hasFin3 := otlayout.HasFeature(c.GSUB, formTags[3], c.ScriptTags, c.LangTags)
	hasMed2 := otlayout.HasFeature(c.GSUB, formTags[5], c.ScriptTags, c.LangTags)
	for i, f := range s.forms {
		switch {
		case f == shapeprep.FormFin2 && !hasFin2, f == shapeprep.FormFin3 && !hasFin3, f == shapeprep.FormMed2 && !hasMed2:
			f = shapeprep.FormFina
		}
		tag, ok := formTag(f)
		if !ok {
			continue
		}
		if mask, shift, ok := plan.FeatureMask(tag); ok && mask != 0 {
			b.Mask[i] |= 1 << shift
		}
	}
}
