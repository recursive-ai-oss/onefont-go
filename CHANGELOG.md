# Changelog

All notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
follows [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [1.3.1] - 2026-12-24

### Fixed

- **Variable fonts and CFF fonts whose glyphs take long to run.** Shaping ran a glyph's variation data or charstring again for every occurrence: a 114 KB font cost 11 seconds for 1,000 letters. Each glyph is now worked out once per face or instance, also one that fails, and all of them within a bound per face or instance that counts the points and data read, so that thousands of glyphs sharing one long glyph or one block of variation data stop there too. A composite glyph shares one variation work limit over its components, and choosing a CFF2 variation data subtable counts its regions.
- **A text cut into many runs** (`ShapeText`, `ShapeRuns`, a text of alternating directions or fonts) gave every run a fresh work budget and growth limit, so a font with tens of thousands of context rules cost minutes and one that multiplies glyphs gave billions of them. The runs of one call now share the budgets of one run of the whole text.
- **Further bounds.** One call may add seven glyphs per character and 256, at most 2^20 or twice the length of the text (a font that makes thousands of glyphs from one letter now returns `ErrLimit`); a table does at most 2^28 units of work in a call, or 384 per character of a longer text; a plan reads at most 2^18 lookup indices and 2^18 subtables; syllables of more than 256 glyphs are not reordered.
- **CFF fonts whose Font DICTs share bytes, and glyph bounds.** A small table naming one long Private DICT from hundreds of Font DICTs was read once per name; `GlyphBounds` built the whole outline to measure it, hundreds of megabytes over a few thousand long glyphs.
- **Layout tables that point at the same data many times.** Lookups, subtables, ligature sets, rules and feature variation conditions shared by offset could cost gigabytes or minutes for a few letters. Building a plan reads them within bounds, and a `Shaper` keeps enough plans that text alternating between scripts does not build them again.
- **Substitutions that move or re-read long stretches of a run** (lookup records that jump back and forth, `morx` rearrangements, very large lookup counts) are charged to the work budget.
- **Text that is one long grapheme cluster**, such as Thai vowels shaped with `WithGraphemeClusters`, took time quadratic in its length (25 seconds for 1 MB).
- **CFF charstrings full of `roll` operators** moved hundreds of values for each operator counted: a roll now counts one for each value it moves towards the operator limit of a glyph.
- **Fonts whose `GPOS` variation rows have thousands of regions** could keep one call summing them for many seconds: one call now sums at most 2^26 regions of rows longer than 64.
- **Large mark filtering sets** asked for by thousands of lookups cost 8 seconds for 100,000 combining marks; a large set is now looked up in one step, with the same result.
- **Name records, named instances, variable colour graphs and WOFF table directories** that multiplied a small file into gigabytes of strings or seconds of work.
- **Text in Apple's fonts is shaped as macOS shapes it.** With Thonburi, Thai vowels and tone marks now combine with their consonants instead of coming out as separate glyphs drawn with dotted circles, and ligatures such as "fi" form in many of Apple's Latin fonts. The cause: a `morx` ligature whose final action is marked only "last" was never stored. 1.2.0, which did not read `morx`, shaped this text wrong too.
- A variation sequence the font's `cmap` lists (an emoji keycap, say) is shaped as one glyph: the selector no longer stays behind as an invisible glyph.
- A text that starts with a combining mark and is turned around to be shaped could give clusters out of order.
- A `morx` lookup that gives glyph 0 now leaves the glyph as it is.
- `ShapeText` and `Bidi.Runs` no longer drop the characters that the bidirectional algorithm removes (joiners, soft hyphens, tag characters, embedding controls) at the end or start of a run or of the text: a flag made of tag characters, such as England's, at the very end of a text was drawn as a plain black flag. The runs now cover every byte, each removed character at the level of the character before it, or the paragraph level when there is none (UAX #9 section 5.2).

### Changed

- A face with a `morx` table is shaped through it even when it also has `GSUB`, as CoreText does. Fonts without `morx` shape exactly as before.
- On a face that shapes through `morx`, Thai, Lao, Indic, Khmer, Myanmar and Universal Shaping Engine text reaches the table as typed (no splitting or reordering first), and on such a face without `GPOS` marks keep the advances the font gives them.

## [1.3.0] - 2026-12-24

### Changed

- `Segmenter.AppendLineBreaks` allocates once, not once per doubling, when the destination has no room (nil or too small): a paragraph of 150 characters cost 6 allocations with a nil destination and now costs 1. A reused destination with room still costs none.
- Faster shaping of complex-script runs with the same glyphs, clusters, advances and offsets: a lookup of several subtables remembers the glyphs each subtable can start at, so a subtable that cannot touch the glyph is passed over (the work budget is charged as before), and the start-glyph set of a lookup is four times finer, so fewer glyphs are tried in vain. Indicative, 20,000 different labels in a Noto subset: Arabic 4.6 to 4.1 µs, Devanagari 13.5 to 10.1 µs per label; plain Latin text already took the short path and is unchanged.
- `Shaper.ShapeText` allocates nothing on a warm `Shaper` (it used to allocate about 6 objects per call): the method is small enough to inline, so its iterator and loop body stay on the caller's stack.
- Faces that shape through `morx` now run each subtable in the order its coverage asks for. In a right-to-left run a subtable sees the glyphs in layout order, the reverse of the text, unless its coverage sets the logical-order bit (0x10000000); the descending bit then turns that order round. Subtables that serve both horizontal and vertical text (bit 0x20000000) apply to horizontal runs.
- `FallbackChain.ShapeRuns` and `Shaper.ShapeText` keep the run, the pieces and the splitting state in the `Shaper`, so a warm `Shaper` iterating a text over a chain allocates nothing (`ShapeRuns`), and `ShapeRuns` only reads its chain, as `ShapeText` does.

### Added

- **`morx` feature requests.** `WithFeatures` now reaches faces that shape through `morx`: the OpenType tags `rlig`, `liga`, `dlig`, `clig`, `hlig`, `smcp`, `pcap`, `c2sc`, `c2pc`, `onum`, `lnum`, `tnum`, `pnum`, `frac`, `afrc`, `sups`, `subs`, `sinf`, `ordn`, `calt`, `swsh`, `cswh`, `zero`, `case`, `cpsp`, `ruby`, `ital`, `mgrk`, `vert`, `vrt2`, `ss01` to `ss20`, and the East Asian form and width tags map to AAT feature type and selector pairs, and each chain's feature table turns its subtables on or off (the chain's default flags decide everything not asked for). Switching off a feature of an exclusive type asks for the default selector the face's `feat` table names.

- **Colour glyph data.** `Face.Colors` and `Instance.Colors` read the `COLR` table: version 0 layer
  lists (`Colors.AppendLayers`) and version 1 paint graphs (`Colors.Root`, `Colors.Paint`, `Colors.Layer`,
  `Colors.AppendStops`, `Colors.ClipBox`, and `Colors.Walk`, which visits a graph in painting order with
  no allocation, explicit state and limits of 64 levels and 65,536 nodes). All 32 paint formats are
  decoded into nine `PaintKind`s (layers, solid, linear, radial and sweep gradients, glyph, colour glyph,
  transform, composite); every transform format arrives as one `Affine`. Variable paints, colour stops
  and clip boxes take their `ItemVariationStore` deltas at an `Instance`. `Face.NumPalettes`,
  `Face.AppendPalette`, `Face.PaletteColor` and `Face.PaletteFlags` read `CPAL`. `ForegroundColor` is the
  palette index that means the text colour.
- **Colour bitmaps and SVG.** `Face.BitmapStrikes`, `Face.BitmapAt` and `Face.BestBitmap` give the encoded
  image (PNG, JPEG or TIFF), strike ppem and placement of a glyph in `sbix` (with `dupe` glyphs) and
  `CBDT`/`CBLC` (index formats 1 to 5, image formats 17, 18 and 19); `Face.SVGDocument` gives the `SVG `
  document that covers a glyph and whether it is gzip data. `Face.ColorFormats` and
  `Face.HasColorGlyphs` say which representations a glyph or a face has.
- **Faces with no outline table** (`CBDT`-only, `sbix`-only and `SVG `-only fonts such as Noto Color Emoji
  as Linux distributions ship it) parse, report metrics and advances, and shape. `Face.HasOutlines`
  tells them apart; `Outline` gives every glyph an empty outline instead of an error.
- **AAT `morx` shaping.** A face with a `morx` table and no `GSUB` is shaped through it: rearrangement
  (all sixteen verbs), contextual, ligature, noncontextual and insertion subtables, lookup table formats
  0, 2, 4, 6, 8 and 10, the chain's default features, descending subtables, with bounds on chains,
  subtables, classes, the ligature stack, glyph count and the number of transitions. Flags, keycaps,
  skin tones and families form in fonts that use it (Apple Color Emoji).
- **Parse size limit.** `WithMaxFileSize` and `DefaultMaxFileSize` (1 GiB, enough for installed colour
  emoji and CJK collections) bound the data `Parse` accepts; the web font limit of `UnwrapWebFont`
  (`WithMaxFontSize`, 64 MiB) is separate.

### Changed

- A ligature made from a zero width joiner and the characters after it (family sequences in some emoji
  fonts) is a glyph of its own and is no longer replaced by the space glyph or dropped as a
  default-ignorable character. A joiner that stays a glyph keeps taking no advance and drawing nothing.
- `FallbackChain.WithEmojiPresentation` treats a tag sequence (the flag of England) as an emoji sequence.
- `Face.Outline`, `Face.GlyphBounds` and the path helpers return an empty outline, not
  `ErrUnsupportedFormat`, for a face that has no outline table.

## [1.2.0] - 2026-12-03

### Changed

- **Plain text shapes several times faster.** A run of letters, digits and
  punctuation with no combining marks, joiners or variation selectors, shaped
  with a face (not an instance of a variable face) from left to right, no
  longer walks every lookup of the font at every glyph. When the font's
  substitutions are single and ligature lookups and its positioning is pair
  kerning (or the legacy `kern` table), and every other lookup provably cannot
  start at a glyph of the run, the run is shaped from per-face and per-plan
  caches. The result is identical to what the general path gives, glyph for
  glyph, cluster for cluster, advance for advance. Anything else (marks, other
  lookups that cover the run's glyphs, right-to-left runs, grapheme clusters,
  feature ranges, instances, scripts with their own shaper) takes the general
  path as before. English prose in Liberation Sans shapes about 9 times
  faster, short table cells about 10 times faster.
- `Segmenter.AppendLineBreaks` breaks ASCII text without decoding it or
  consulting the property tables, and the common pairs of line break classes
  are decided first for all text; line breaking of ASCII is about 2.8 times
  faster. Results are unchanged.
- `FallbackChain.Runs` and `FallbackChain.AppendRuns`: a chain of one font
  gives its single run without finding grapheme clusters, ASCII text is split
  without decoding, and `Runs` reuses its working buffers between calls.
  Results are unchanged.

## [1.1.1] - 2026-12-03

### Fixed

- **Tatweel:** a run made only of Common characters that Arabic text uses
  (the tatweel U+0640, the Arabic comma) is shaped as Arabic when no script is
  given and none is carried, so a span of tatweels gets its initial, medial and
  final forms. `hb-shape` leaves such a run without a script; browsers give it
  the script of the text around it.
- **Faces without a GPOS table place combining marks.** Each mark is placed
  from the glyph boxes by its combining class (above, below, attached, left,
  centre and right, double marks, Hebrew points, Arabic and Syriac vowel
  signs), and marks stacked on one base rise over each other, matching
  `hb-shape`. A mark with no class keeps its place but gives up its advance.
  Faces with a GPOS table, and the Indic, Universal Shaping Engine, Khmer,
  Myanmar, Thai, Lao, Tibetan, Hangul, N'Ko and Mongolian shapers, are
  unchanged.
- In a face without GDEF glyph classes only nonspacing marks lose their
  advance; spacing and enclosing marks (Mc, Me) keep it, as `hb-shape` does.
- The deprecated combining marks U+0340, U+0341, U+0343 and U+0344 are shaped
  as the plain marks they are equivalent to, even when the face maps them, and
  a base with marks after it is decomposed and recomposed even when the face
  maps the base itself (a Greek question mark before a mark, say).

## [1.1.0] - 2026-12-03

### Added

- **Web fonts:** `UnwrapWebFont` unpacks WOFF 1.0 and WOFF 2.0 files (including
  WOFF2 collections and the `glyf`, `loca` and `hmtx` transforms) to a plain
  font for `Parse`; `IsWebFont` tells the two apart and `WithMaxFontSize`
  bounds the unpacked size (default 64 MiB). The Brotli decoder it needs is
  our own, in the standard library only, with the RFC 7932 dictionary.
- **Hinting data:** `Face.GlyphDescription` and `Instance.GlyphDescription`
  give a glyph's points, contour ends, instructions and composite components,
  and `Face.Hinting` the `fpgm`, `prep`, `cvt `, `gasp` and `maxp` data a
  TrueType interpreter needs.
- **Shaping:** `WithGraphemeClusters` makes clusters whole UAX #29 grapheme
  clusters (conjuncts included, GB9c); `WithFeatureRanges`, `FeatureRange` and
  `ParseFeatureRange` limit a feature to part of the text (`liga[3:5]`).
- **Fallback:** `FallbackChain.WithEmojiPresentation` sends emoji sequences
  (variation selector 16, keycaps, ZWJ sequences, modifiers, flags) to the
  first colour font that covers them.
- **Dictionary line breaking:** `Segmenter.AppendLineBreaks` allows a break
  between the words of a run of Thai, Lao, Khmer or Burmese letters, which
  UAX #14 leaves to a dictionary, as browsers do. The words come from list
  tables built into the library (generated by `tools/dictgen` from ICU's
  dictionary data files; sources and notices in `THIRD-PARTY-NOTICES.md`,
  about 1.1 MiB of tables). Text outside the lists stays together up to the
  next word. `Segmenter.NoDictionary` restores the rules of UAX #14 alone.

### Changed

- Line breaking for Thai, Lao, Khmer and Burmese now uses the built-in word
  lists by default, so `LineBreaks` and `Lines` return breaks between the words
  of such a run where 1.0.0 returned none. `Segmenter.NoDictionary` restores
  the rules of UAX #14 alone.

### Fixed

- The tatweel (U+0640) takes its joining forms like a dual-joining letter, so
  a leading, trailing or medial tatweel joins its neighbours.
- Hebrew points the font has no glyph for no longer add their advance width.
- A font with no space glyph no longer shows default-ignorable characters
  (variation selectors, joiners, soft hyphens) as `.notdef` boxes: they leave
  no glyph, as in HarfBuzz.
- A cluster with the text variation selector (U+FE0E) never counts as an
  emoji sequence, wherever the selector stands.

## [1.0.0] - 2026-12-02

First release.

### Added

- **Fonts:** `Parse` over the caller's bytes (lazy, bounds-checked tables) for
  TrueType, OpenType CFF, CFF2 and TrueType Collections (`WithFace`,
  `NumFaces`); `cmap` lookup including variation selectors; `head`, `hhea`,
  `hmtx`, `OS/2`, `name` and `post` metrics and names; legacy `kern`.
- **Outlines:** `Face.Outline` into a `PathSink`, `Face.GlyphPath` into a
  `Path`, glyph bounds, `Affine` transforms with `Scale`, `Translate` and `Mul`.
- **Variable fonts:** `fvar`, `avar`, `gvar`, `HVAR`, `MVAR` and CFF2 variation
  data through `Instance`, `InstanceAt`, `InstanceNamed` and `Normalize`; axes
  and named instances.
- **Shaping:** `Shape` and the reusable `Shaper` with GSUB lookups 1 to 8 and
  GPOS lookups 1 to 9, all lookup flags, feature variations, features
  (`ParseFeature`), languages, scripts and directions; shapers for Arabic,
  Syriac, N'Ko, the Indic scripts, Khmer, Myanmar, Tibetan, the Universal
  Shaping Engine scripts, Thai, Lao and Hangul; `Shaper.ShapeRuns` for runs cut
  by the caller; glyph origins (`WithOrigins`); pair kerning (`Kerning`).
- **Bidi:** `Bidi` implementing UAX #9 at Unicode 17.0.0 with levels, runs,
  visual order and mirroring lookup (`BidiMirror`).
- **Segmentation:** `Segmenter` and iterators for UAX #14 line breaks and
  UAX #29 grapheme, word and sentence boundaries at Unicode 17.0.0, plus
  `IsEastAsianWide`, `IsSyllableScript` and `JoiningTypeOf`.
- **Fallback:** `FallbackChain`, `FontRuns` and `ShapeText`, which resolves
  bidi, chooses a font per grapheme cluster and shapes every piece in visual
  order.
- **Robustness:** bounded work, nesting and growth in shaping, charstrings,
  composite glyphs and variation data; errors that wrap `ErrInvalidFont`,
  `ErrUnsupportedFormat`, `ErrFaceIndex`, `ErrGlyphID`, `ErrLimit`,
  `ErrInvalidArgument` and `ErrNotFound`; fuzz targets for the parsers, the
  shaper and the Unicode algorithms.
- **Documentation:** package documentation, a runnable `Example` for each
  feature, and benchmarks against other Go packages in `bench/`.
