package onefont

import (
	"iter"
	"math"
	"strconv"
	"strings"
	"sync"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/ucd"
)

// Font is a font a text can be shaped with, a glyph source for fallback and a
// source of metrics and outlines: a *Face at its default design, or an
// *Instance of a variable face at one location. Code that only needs glyphs
// and metrics takes a Font and accepts either.
//
// The interface is sealed: it cannot be implemented outside this package, so
// the shaping engine can rely on its inputs. A type that embeds a Font to
// wrap it shapes as the wrapped font does. An *Instance answers GlyphIndex,
// GlyphIndexVariation, NumGlyphs and UnitsPerEm from its face; Advance,
// HMetrics, Metrics, outlines, bounds and kerning follow the instance's
// location.
type Font interface {
	// GlyphIndex returns the glyph for r, or 0 when the font has none.
	GlyphIndex(r rune) GlyphID
	// GlyphIndexVariation returns the glyph for r followed by the variation
	// selector, and false when the font has no entry for the pair.
	GlyphIndexVariation(r, selector rune) (g GlyphID, ok bool)
	// NumGlyphs returns the glyph count.
	NumGlyphs() int
	// UnitsPerEm returns the size of the em square in font units.
	UnitsPerEm() int32
	// Advance returns the horizontal advance of glyph g in font units.
	Advance(g GlyphID) int32
	// HMetrics returns the advance and left side bearing of glyph g.
	HMetrics(g GlyphID) (advance, lsb int32)
	// Metrics returns the font-wide metrics.
	Metrics() Metrics
	// Outline sends glyph g's outline to sink.
	Outline(g GlyphID, sink PathSink) error
	// GlyphPath returns glyph g's outline as a Path.
	GlyphPath(g GlyphID) (Path, error)
	// GlyphBounds returns the tight and control boxes of glyph g's outline.
	GlyphBounds(g GlyphID) (tight, control Rect, err error)
	// Kerning returns the pair adjustment of (left, right); see [Shaper.Kerning].
	Kerning(left, right GlyphID) int32

	shapeFont() (*Face, *Instance)
}

func (f *Face) shapeFont() (*Face, *Instance) { return f, nil }
func (i *Instance) shapeFont() (*Face, *Instance) {
	if i == nil {
		return nil, nil
	}
	return i.face, i
}

// maxShapeText is the longest text, in bytes, one shaping call takes. Text
// positions are kept in 32 bits.
const maxShapeText = 1 << 30

// Direction is the direction a run of text is shaped in.
type Direction uint8

// String names the direction: "auto", "ltr" or "rtl".
func (d Direction) String() string {
	switch d {
	case DirectionLTR:
		return "ltr"
	case DirectionRTL:
		return "rtl"
	}
	return "auto"
}

// Directions for [WithDirection], [TextRun] and [Bidi.Resolve].
const (
	// DirectionAuto takes the direction of the first strong character of the
	// text (UAX #9 rules P2 and P3), left to right when there is none.
	DirectionAuto Direction = iota
	// DirectionLTR is left to right (a bidi level of 0).
	DirectionLTR
	// DirectionRTL is right to left (a bidi level of 1).
	DirectionRTL
)

// Feature is an OpenType feature setting: the four-character tag and a
// value. Value 0 turns a feature off, 1 on; a larger value picks an
// alternate for features that have them (salt=2).
type Feature struct {
	Tag   Tag
	Value uint32
}

// String formats the setting in the form [ParseFeature] reads: the tag alone
// ("liga") for value 1, "-liga" for 0 and "salt=2" for any other value.
// Spaces that pad the tag are left out.
func (f Feature) String() string {
	tag := strings.TrimRight(f.Tag.String(), " ")
	switch f.Value {
	case 1:
		return tag
	case 0:
		return "-" + tag
	}
	return tag + "=" + strconv.FormatUint(uint64(f.Value), 10)
}

// ParseFeature reads a feature setting in the form hb-shape and CSS-like
// tools use: "liga" or "+liga" (on), "-liga" (off), "kern=0", "salt=2", with
// "on" and "off" accepted as values. Tags of fewer than four characters are
// padded with spaces. Ranges such as "liga[3:5]" are not supported and give
// an error.
func ParseFeature(s string) (Feature, error) {
	f, err := otlayout.ParseFeature(s)
	if err != nil {
		return Feature{}, err
	}
	return Feature{Tag: Tag(f.Tag), Value: f.Value}, nil
}

// shapeParams holds the options of one call.
type shapeParams struct {
	dir      Direction
	script   string
	carried  string
	origins  bool
	language string
	features []Feature
}

// ShapeOption configures a shaping call.
type ShapeOption func(*shapeParams)

// WithDirection sets the direction of the run. The default is
// [DirectionAuto].
func WithDirection(d Direction) ShapeOption { return func(p *shapeParams) { p.dir = d } }

// WithScript sets the script by its ISO 15924 code ("Latn", "Arab", "Hebr";
// case does not matter). The default, and the result of an unknown code, is
// the script of the first character that has one (not Common or Inherited),
// or the one [WithDefaultScript] names when no character has one. A given
// code forces the script: the text need not agree with it, so Arabic letters
// shaped as "Latn" get no joining forms. A run is shaped as one script; split
// mixed text first, or use [Shaper.ShapeRuns].
func WithScript(code string) ShapeOption { return func(p *shapeParams) { p.script = code } }

// WithDefaultScript sets the script, by its ISO 15924 code, that a run is
// shaped as when none of its characters has a script of its own (digits,
// spaces and punctuation have none). It is the script a paragraph layout
// carries from the run before. [WithScript] takes precedence: it fixes the
// script whatever the text holds. An unknown code is ignored, so a run
// without a script of its own is then shaped by the default shaper. See
// [Shaper.ShapeRuns], which carries the script along by itself.
func WithDefaultScript(code string) ShapeOption { return func(p *shapeParams) { p.carried = code } }

// WithOrigins asks for [Run.Origins]: for every glyph, the byte offset of the
// character it was made from. It costs one more slice per run, so it is off by
// default.
func WithOrigins() ShapeOption { return func(p *shapeParams) { p.origins = true } }

// WithLanguage sets the language as a BCP 47 tag ("tr", "zh-Hant", "sr-Cyrl").
// It selects the font's language system for the lookups and so language
// specific forms. The default is no language.
func WithLanguage(tag string) ShapeOption { return func(p *shapeParams) { p.language = tag } }

// WithFeatures sets features on top of the script's defaults. Later settings
// of a tag replace earlier ones. Features the font does not have are
// ignored.
func WithFeatures(features ...Feature) ShapeOption {
	return func(p *shapeParams) { p.features = append(p.features, features...) }
}

// GlyphInfo is one glyph of a [Run].
type GlyphInfo struct {
	Glyph GlyphID
	// Cluster is the byte offset in the text of the first character the glyph
	// stands for. See Run.
	Cluster int
	// AdvanceX and AdvanceY are the pen movement after the glyph, OffsetX and
	// OffsetY where the glyph is drawn relative to the pen, y up, all in font
	// units.
	AdvanceX, AdvanceY, OffsetX, OffsetY int32
}

// Run is the result of shaping: the glyphs of a text in visual order, left
// to right, as hb-shape prints them. For a right-to-left run that is the
// reverse of logical order. A Run is reused by passing it to [Shaper.Shape]
// again, which keeps its storage.
//
// Advances and offsets are whole font units: for an instance of a variable
// font each glyph's advance is the rounded value, so Width is the sum of the
// rounded advances.
//
// Glyphs, Clusters, AdvanceX, AdvanceY, OffsetX and OffsetY always have equal
// length: Run.At, Run.All and Run.Width rely on it, and At panics when it is
// broken. A caller may reslice them, all together and by the same amount, or
// read and write the elements, but must not append to one of them alone.
// Origins is either empty or as long as the others. The shaper itself
// reinitialises every slice on each call, so a Run needs no reset.
//
// Clusters follow HarfBuzz's default (monotone grapheme) level: a glyph's
// cluster is the byte offset of the first character it stands for; the
// glyphs one character splits into share its cluster; a ligature has the
// cluster of its first component; a combining mark, or a zero width joiner,
// has the cluster of the character before it, and so has the second letter of
// a flag (a pair of regional indicators). Clusters never increase from
// left to right in a right-to-left run and never decrease in a left-to-right
// run.
type Run struct {
	Glyphs   []GlyphID
	Clusters []int
	AdvanceX []int32
	AdvanceY []int32
	OffsetX  []int32
	OffsetY  []int32

	// Direction is the direction the run was shaped in, DirectionLTR or
	// DirectionRTL, never DirectionAuto.
	Direction Direction
	// Script is the ISO 15924 code of the script the run was shaped as. "Zyyy"
	// (Common) means the run had no script: none was given, no character of
	// the text has one, and no default script applied.
	Script string

	// Origins holds, for every glyph, the byte offset in the text of the
	// character it was made from, when the call had [WithOrigins]; otherwise
	// it is empty. A glyph that stands for one character has that character
	// (a vowel sign split in two has it twice), a ligature the first character
	// it replaced, and a glyph the shaper moved (a vowel sign drawn before its
	// consonant, a reph drawn after its base) the character it came from, not
	// the one whose cluster it joined. Clusters, by contrast, are the
	// grapheme-level values described above.
	Origins []int
}

// Len returns the number of glyphs.
func (r *Run) Len() int { return len(r.Glyphs) }

// At returns glyph i. It panics when i is out of range, like indexing.
func (r *Run) At(i int) GlyphInfo {
	return GlyphInfo{r.Glyphs[i], r.Clusters[i], r.AdvanceX[i], r.AdvanceY[i], r.OffsetX[i], r.OffsetY[i]}
}

// All yields the glyphs left to right.
func (r *Run) All() iter.Seq2[int, GlyphInfo] {
	return func(yield func(int, GlyphInfo) bool) {
		for i := range r.Glyphs {
			if !yield(i, r.At(i)) {
				return
			}
		}
	}
}

// Width returns the sum of the horizontal advances, in font units. The sum
// stops at the largest or smallest int32 rather than wrapping; a run that
// wide has no sensible width anyway.
func (r *Run) Width() int32 {
	var w int64
	for _, a := range r.AdvanceX {
		w += int64(a)
	}
	return int32(max(math.MinInt32, min(math.MaxInt32, w)))
}

func (r *Run) reset() {
	r.Glyphs, r.Clusters = r.Glyphs[:0], r.Clusters[:0]
	r.AdvanceX, r.AdvanceY = r.AdvanceX[:0], r.AdvanceY[:0]
	r.OffsetX, r.OffsetY = r.OffsetX[:0], r.OffsetY[:0]
	r.Origins = r.Origins[:0]
}

var shaperPool = sync.Pool{New: func() any { return NewShaper() }}

// Shape shapes text with font and returns the glyphs. Script and direction
// are taken from the text unless [WithScript] and [WithDirection] say
// otherwise. It uses a pooled [Shaper]; to shape many texts without
// allocating, keep a Shaper and a Run and call [Shaper.Shape].
//
// Text is UTF-8; each invalid byte shapes as U+FFFD. The error is non-nil
// only when font is nil ([ErrInvalidArgument]), or when the text is longer
// than 1 GiB or the font's lookups would grow the run past the growth limit
// ([ErrLimit]).
//
// A hostile font cannot make Shape run long or grow without bound. For a
// text of n characters, the lookups of each table together take at most about
// (n+8)*(64+4*L) steps for L lookups plus a fixed allowance; when that runs
// out the remaining lookups are skipped and the glyphs so far are returned.
// A run may not grow past 4*n glyphs (8192 at least), nor by more than 2^20
// glyphs: a substitution that would pass that makes Shape return [ErrLimit]
// instead of a truncated run. Lookups applied from inside lookups nest at
// most 8 deep, and no lookup list, class table or extension chain is followed
// by recursion. Memory is proportional to the run's length, so it is bounded
// by the text's length plus the growth limit.
func Shape(text string, font Font, opts ...ShapeOption) (*Run, error) {
	s := shaperPool.Get().(*Shaper)
	defer shaperPool.Put(s)
	run := new(Run)
	if err := s.Shape(run, text, font, opts...); err != nil {
		return nil, err
	}
	return run, nil
}

// blockedScript says whether code names no script a run is shaped as.
func scriptShapable(s ucd.Script) bool {
	return s != ucd.Script_Zzzz && s != ucd.Script_Zyyy && s != ucd.Script_Zinh
}
