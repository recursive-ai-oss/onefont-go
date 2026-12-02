// Package shaping defines what a script shaper is and holds the shapers that
// need no package of their own: the default shaper and the Hebrew one.
//
// A shaping run goes through these steps, driven by the root package:
//
//  1. Prepare rewrites the run's characters: normalisation, reordering,
//     inserting dotted circles. It works on runes and keeps, for every output
//     rune, the index of the input rune it came from.
//  2. The characters are mapped to glyphs and every glyph gets its character,
//     cluster, mask and class properties.
//  3. Setup sets per-glyph masks and syllable numbers for the features the
//     shaper added.
//  4. The substitution lookups run, stage by stage. The pause callbacks the
//     shaper registered with its [otlayout.PlanBuilder] run between stages
//     and may reorder glyphs.
//  5. Advances are set, then the positioning lookups run.
//  6. Finish does the script's last fix-ups.
//
// Plans are built once per font, script, language and feature list and
// reused, so Features runs rarely and must not depend on the text. A Shaper
// value belongs to one root-level shaper and is never used by two goroutines
// at once; it may keep scratch buffers and per-run state between its hooks.
package shaping

import (
	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/ucd"
)

// Context describes the run being shaped. The engine fills it in; a shaper
// only reads it. The fields up to Features are fixed for a plan; Covers and
// Glyph are the face's.
type Context struct {
	// Script is the script the run is shaped as, Language its BCP 47 tag
	// (possibly empty), Dir its direction.
	Script   ucd.Script
	Language string
	Dir      otlayout.Direction

	// ScriptTags and LangTags are the candidate OpenType tags, best first,
	// as the plan selects its lookups with.
	ScriptTags []otlayout.Tag
	LangTags   []otlayout.Tag

	// GSUB, GPOS and GDEF are the face's layout tables; any may be nil.
	GSUB, GPOS *otlayout.Table
	GDEF       *otlayout.GDEF

	// Features are the caller's feature settings, in order.
	Features []otlayout.Feature

	// Glyph returns the glyph for a character, 0 when the face has none.
	Glyph func(r rune) uint32
	// Covers reports whether the face has a glyph for r.
	Covers func(r rune) bool
	// Advance returns the design advance of glyph g in font units, at the
	// face's variation location. A shaper that places marks itself, after
	// the engine has zeroed their advances, reads their widths here.
	Advance func(g uint32) int32
}

// Text is a run's characters between steps 1 and 2. Src[i] is the index, in
// the text the engine started with, of the character Runes[i] came from.
// Hooks may change both slices, keeping them the same length.
type Text struct {
	Runes []rune
	Src   []int32
}

// Behavior holds switches for the engine's common steps.
type Behavior uint32

const (
	// KeepMarkAdvances stops the engine from setting the advance of mark
	// glyphs to zero after positioning.
	KeepMarkAdvances Behavior = 1 << iota
	// NoKernFallback stops the engine from applying the legacy kern table
	// when the face has no GPOS kern feature.
	NoKernFallback
	// KeepIgnorables stops the engine from replacing default-ignorable
	// characters (zero width joiners, variation selectors and the like) by
	// an empty space glyph.
	KeepIgnorables
)

// Shaper is one script's shaping behaviour. Embed [Base] to get the no-op
// version of every method; a shaper then implements only the steps it needs,
// and new steps can be added to Base without breaking it.
type Shaper interface {
	// Features adds the script's features, in order, with pauses between
	// stages, to pb. The caller's features are added afterwards. Called when
	// a plan is built.
	Features(pb *otlayout.PlanBuilder, c *Context)

	// Prepare rewrites t before glyph mapping.
	Prepare(c *Context, t *Text)

	// Setup runs after characters became glyphs and before the first lookup.
	// b holds the run in logical order with every glyph's mask set to
	// plan.GlobalMask(); b.Cp is the character of each glyph. The shaper sets
	// masks (see plan.FeatureMask), syllable numbers and glyph properties.
	Setup(c *Context, plan *otlayout.Plan, b *otlayout.Buffer)

	// Finish runs after positioning, before the engine's common clean-up.
	Finish(c *Context, b *otlayout.Buffer)

	// Behavior returns the switches for the engine's common steps.
	Behavior() Behavior
}

// Base implements every Shaper method as a no-op, with the default behaviour.
type Base struct{}

// Features does nothing.
func (Base) Features(*otlayout.PlanBuilder, *Context) {}

// Prepare does nothing.
func (Base) Prepare(*Context, *Text) {}

// Setup does nothing.
func (Base) Setup(*Context, *otlayout.Plan, *otlayout.Buffer) {}

// Finish does nothing.
func (Base) Finish(*Context, *otlayout.Buffer) {}

// Behavior returns 0.
func (Base) Behavior() Behavior { return 0 }

// Constructor makes a Shaper. The routing table holds constructors, and each
// root-level shaper calls one the first time it meets the script and keeps
// the result.
type Constructor func() Shaper
