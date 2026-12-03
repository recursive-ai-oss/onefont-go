# Changelog

All notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
follows [Semantic Versioning](https://semver.org/).

## [Unreleased]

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
