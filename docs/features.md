# What onefont covers

## Fonts, shaping, bidi, segmentation

- **Fonts:** TrueType (`glyf`), OpenType CFF and CFF2, TrueType Collections;
  `cmap` (formats 0, 4, 6, 10, 12, 13 and 14 variation selectors), `head`, `hhea`, `hmtx`, `OS/2`, `name`,
  `post`, `kern`, GDEF, GSUB, GPOS; metrics, names, outlines into a small path
  sink (move, line, quad, cubic), bounds and affine transforms.
- **Variable fonts:** `fvar`, `avar`, `gvar`, `HVAR`, `MVAR`, CFF2 blends and
  item variation stores; named instances; feature variations.
- **Shaping:** GSUB lookups 1 to 8 and GPOS lookups 1 to 9 with every lookup
  flag, mark filtering sets, contextual and chained lookups and extension
  lookups; features and BCP 47 languages mapped to OpenType language systems;
  script itemisation. Shapers for Arabic (with Syriac and N'Ko), the Indic
  scripts, Khmer, Myanmar, Tibetan, the Universal Shaping Engine scripts, Thai
  and Lao, and Hangul.
- **Bidi:** UAX #9 at Unicode 17.0.0: paragraph and explicit levels, isolates,
  brackets, line reordering (rules L1 and L2) and mirroring lookup.
- **Segmentation:** UAX #14 line breaks (with the mandatory flag) and UAX #29
  grapheme, word and sentence boundaries, default rules, Unicode 17.0.0. Line
  breaking also finds word boundaries in Thai, Lao, Khmer and Burmese text with
  built-in word lists (`Segmenter.NoDictionary` turns that off).
- **Colour glyphs:** `COLR` version 0 layers and version 1 paint graphs (every
  paint format, gradients, transforms, composite modes, clip boxes, variable
  paints at an instance) with `CPAL` palettes; `sbix` and `CBDT`/`CBLC` bitmaps
  (the encoded image, strike and placement); `SVG ` documents. The package
  gives the data; drawing it is the caller's. Faces with no outline table (Noto
  Color Emoji as Linux ships it) parse, have metrics and shape. Faces with an
  AAT `morx` table (Apple Color Emoji and many of Apple's text fonts) shape
  through it instead of GSUB, so flags, keycaps, skin tones, families,
  ligatures and Thai and Indic forms come out as on macOS. The `kerx` and
  `ankr` positioning tables and Apple's version 1.0 `kern` table are not read.
- **Fallback:** a font per grapheme cluster over a chain of faces you supply,
  each run shaped with its own font's tables.
- **Unicode data:** generated from the Unicode Character Database by
  `tools/ucdgen` (`cd tools && go run ./ucdgen -check` verifies the checked-in
  tables against the pinned source files); Unicode 17.0.0.

## What it does not do

Rasterizing glyphs, running a hinting program, painting or decoding colour
glyphs (COLR paints, PNG, JPEG or SVG images), vertical layout
and paragraph layout belong to the programs built on top. `GlyphDescription`
and `Hinting` give a hinting interpreter the points, instructions and tables
it needs. `Parse` reads plain fonts only; `UnwrapWebFont` unpacks WOFF and
WOFF2 files first.
