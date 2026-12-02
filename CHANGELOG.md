# Changelog

All notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
follows [Semantic Versioning](https://semver.org/).

## [1.0.0] - Unreleased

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
