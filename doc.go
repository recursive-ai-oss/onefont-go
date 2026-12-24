// Package onefont parses fonts, shapes text, resolves bidi, breaks lines and
// falls back across fonts in pure Go, from the standard library alone: no cgo,
// no unsafe, no HarfBuzz. Fonts come in as byte slices and the library reads
// no files. It parses faster than golang.org/x/image/font/sfnt and
// go-text/typesetting and shapes the paragraphs measured faster than go-text,
// allocates nothing per call once its buffers are warm,
// and covers TrueType, CFF and variable fonts, OpenType shaping with the
// Arabic, Indic, USE, Thai/Lao and Hangul shapers, Unicode bidi (UAX #9),
// line and text segmentation (UAX #14, UAX #29) and font fallback. Hostile
// fonts return errors, never panics.
//
// # Two layers
//
// The low layer gives full access: [Parse] a [Face], read its tables, look up
// glyphs, draw outlines into a [PathSink], make an [Instance] of a variable
// face, fill a [Run] with a reusable [Shaper], resolve a [Bidi], cut text with
// a [Segmenter], split it over a [FallbackChain]. The happy path is built
// from those pieces and needs one call each:
//
//	face, err := onefont.Parse(data)                     // see [Parse]
//	run, err := onefont.Shape("Hello", face)             // see [Shape]
//	for sr, err := range onefont.ShapeText(text, chain)  // see [ShapeText]
//	for b := range onefont.LineBreaks(text)              // see [LineBreaks]
//	path, err := face.GlyphPath(face.GlyphIndex('A'))    // see [Face.GlyphPath]
//
// # Fonts
//
// Parse reads the table directory and keeps the caller's bytes; tables are
// read when asked for, every offset and count is checked, and a damaged font
// gives an error that wraps [ErrInvalidFont] (or [ErrUnsupportedFormat],
// [ErrFaceIndex], [ErrGlyphID]), never a panic. The caller must not change
// the bytes while the Face is in use. TrueType, CFF, CFF2 and TrueType
// Collections are read; WOFF and WOFF2 files are unpacked first with
// [UnwrapWebFont]. [Font] is implemented by
// *Face and *Instance, and is what shaping, fallback and kerning take.
//
// # Shaping
//
// [Shape] and [Shaper.Shape] take UTF-8 text and a Font and return the glyphs
// in the visual order hb-shape prints them: glyph IDs, clusters, advances and
// offsets. A [Shaper] keeps its buffers and lookup plans, so shaping into a
// reused Run allocates nothing once they have grown. Options set the
// direction, script, language and features. Shaping applies GSUB and GPOS
// with all lookup types and flags, and the script's own shaper. Hostile fonts
// and texts are bounded: work, nesting and growth budgets stop a lookup that
// would exceed them, and the result is then a valid run that a well-formed
// font would not have given.
//
// # Bidi and fallback
//
// [Shaper.ShapeText] shapes text of any mix of directions and fonts: it
// resolves bidi per paragraph, picks a font per grapheme cluster from a
// [FallbackChain], shapes every piece in its own font and direction and yields
// the pieces in display order. [Bidi] and [FallbackChain] can also be used on
// their own.
//
// # Segmentation
//
// [Segmenter] and the iterator functions ([LineBreaks], [Lines],
// [GraphemeBreaks], [Graphemes], [WordBreaks], [Words], [SentenceBreaks],
// [Sentences]) implement the default rules of UAX #14 and UAX #29 for
// Unicode 17.0.0. Every list of boundaries holds the boundaries after
// offset 0, up to and including len(text).
//
// # Outlines
//
// [Face.Outline] and [Instance.Outline] draw into a [PathSink]; [Path] records
// them and [Path.Transform] moves them with an [Affine]. Outlines are in font
// units, y up. TrueType outlines use quadratic curves and CFF outlines cubic
// ones; neither is converted.
//
// # Colour glyphs
//
// A face may draw a glyph in colour in four ways, and [Face.ColorFormats] says
// which a glyph has: COLR version 0 layers and version 1 paint graphs
// ([Face.Colors], [Instance.Colors]; walk a graph with [Colors.Walk], read
// palettes with [Face.AppendPalette]), bitmaps in sbix or CBDT/CBLC strikes
// ([Face.BestBitmap], [Face.BitmapAt]) and SVG documents ([Face.SVGDocument]).
// The package reads the tables and hands over the data; it never decodes an
// image or draws a paint. A face with none of glyf, CFF or CFF2 ([Face.HasOutlines])
// is read like any other, and gives every glyph an empty outline. Shaping a
// face with an AAT morx table runs the morx chains instead of GSUB, with the
// features of [WithFeatures] mapped to AAT feature settings. The characters
// reach the chains as typed (no script shaper splits or moves Thai, Lao, Indic,
// Khmer, Myanmar or Universal Shaping Engine text first), GPOS still positions,
// and without it marks keep the advances the font gives them. The kerx and ankr tables and
// Apple's version 1.0 kern table are not read.
//
// # Units and offsets
//
// Positions in text are byte offsets into the UTF-8 string, everywhere:
// clusters, break lists, run ranges, bidi paragraph and run bounds. The one
// exception is [Bidi.Levels] and [Bidi.LineLevels], which have one entry per
// rune. Invalid UTF-8 is read as one U+FFFD per invalid byte.
//
// Font-space quantities follow one rule. Integer quantities in font design
// units (advances, bearings, metrics, kerning, glyph offsets in a Run) are
// int32. Fractional quantities (outline points, bounds, variation axis
// values) are float32. Counts and indices are int. A variable font's advances
// and metrics are rounded to whole font units, halves up, at the instance,
// and shaping rounds each glyph's advance, so a run's width is the sum of the
// rounded advances, as hb-shape reports it. The script of a shaping call is
// an ISO 15924 code ("Latn", "Arab"), and OpenType tags are [Tag] values.
//
// # Concurrency
//
// A [Face] and an [Instance] are immutable and safe for concurrent use. A
// [Shaper], [Bidi], [Segmenter] and [FallbackChain] keep scratch buffers and
// are not safe for concurrent use; use one per goroutine. They are meant to
// be reused. A [Run] filled by a Shaper, and the slices a Bidi returns, belong
// to the caller until the next call that fills them. The package-level
// functions ([Shape], [ShapeText], [LineBreaks] and the like) use their own
// state and are safe for concurrent use; [Shaper.ShapeText] only reads the
// chain it is given, so a chain may be shared.
//
// # Errors and limits
//
// Errors are values to match with errors.Is: the font classes above,
// [ErrInvalidArgument] for a nil font or an empty chain, [ErrLimit] for a text
// longer than 1 GiB or font data over the size limit of [Parse], [ErrNotFound] for a name that matches nothing. No input
// makes a function in this package panic or run without bound; a limit that a
// call reaches either returns an error or, inside shaping, shortens the work
// as described at [Shape].
package onefont
