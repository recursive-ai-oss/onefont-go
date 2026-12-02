# onefont for Go

Pure-Go font parsing, OpenType text shaping, bidi, segmentation and font fallback.

```
import "recursiveai.org/go/onefont"
```

Work in progress; the API is not stable.

## What works today

- **Bidi (UAX #9, Unicode 17.0.0):** `onefont.Bidi` resolves embedding levels for paragraphs (rules P2 to I2), applies L1 and L2 per line, and gives the visual order and direction runs of a line. Positions are byte offsets in the text, as everywhere else in the package; levels are one per rune. `onefont.ShapeText` combines it with font fallback and shaping for mixed-direction text.
- **Segmentation (UAX #14, UAX #29, Unicode 17.0.0):** `onefont.Segmenter` and the `Graphemes`, `Words`, `Sentences`, `Lines` iterators find line break opportunities (with the mandatory flag) and grapheme cluster, word and sentence boundaries, with the default rules.
- **Unicode tables:** generated from the Unicode Character Database by `tools/ucdgen` (`cd tools && go run ./ucdgen -check` verifies the checked-in tables against the pinned source files).

The Unicode conformance files are not stored here. To run them, set `ONEFONT_CONFORMANCE_DIR` to a directory holding `BidiTest.txt`, `BidiCharacterTest.txt`, `GraphemeBreakTest.txt`, `WordBreakTest.txt`, `SentenceBreakTest.txt` and `LineBreakTest.txt` from <https://www.unicode.org/Public/17.0.0/ucd/>; without it those tests are skipped.

## Licence

Licensed under either of the MIT licence ([LICENSE-MIT](LICENSE-MIT)) or the Apache License 2.0
([LICENSE-APACHE](LICENSE-APACHE)), at your option. Copyright Recursive AI, LLC.

The Unicode Character Database tables generated into this module are covered by the Unicode License v3.
