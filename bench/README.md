# Benchmarks against Go competitors

A separate module, so the library's `go.mod` stays free of dependencies. It
compares onefont with:

| Competitor | Rows |
|---|---|
| `github.com/go-text/typesetting` (`font`, `shaping`) v0.3.5 | parse, cmap, advances, outlines, shaping |
| `golang.org/x/image/font/sfnt` v0.48.0 | parse, cmap, advances, outlines |
| `golang.org/x/text/unicode/bidi` v0.44.0 | bidi runs |
| `github.com/rivo/uniseg` v0.4.7 | grapheme, line, word and sentence boundaries |

The competitors are used through their public APIs only.

## Correctness first

`go test .` runs the checks; `run.sh` runs them before it times anything.

- **Shaping:** every row's text is shaped by both libraries and compared glyph by glyph: glyph IDs, clusters (as rune indices), advances and offsets, in font units (go-text is run at one pixel per font unit). Every row agrees exactly, so every row is timed.
- **Parsing:** for each text, the cmap glyph, the advance and the outline (every command and point, with the closing edge normalised; x/image's implied TrueType points are rounded to whole units, so that comparison allows half a unit) agree across all three libraries.
- **Bidi:** the runs of x/text and onefont have the same directions in the same visual order.
- **Segmentation:** boundary lists of onefont and uniseg are equal on the inputs used. uniseg 0.4.7 predates the Indic conjunct rule of Unicode 15.1 (GB9c), so the grapheme input has no Devanagari conjunct; onefont follows Unicode 17.0.0 and breaks differently on one.

## What the rows measure

- **Shape** (`BenchmarkShape`): a paragraph each of Latin (kern, liga), Arabic, Devanagari, Thai, CJK (CFF) and a mixed Latin/Hebrew/Arabic text, pre-split into runs by script and direction so both libraries shape identical pieces. Reused shapers, warm. onefont shapes UTF-8 into a reused `Run` and allocates nothing; go-text takes a `[]rune` (converted before timing) and returns a fresh `Output` per call, which is its API. `gotext` skips glyph extents (`ShapeNoExtents`), as onefont computes none; `gotext-ext` is the plain `Shape`.
- **Parse** (`BenchmarkParse`): `Parse(data)` of a TrueType and a CFF face. onefont checks the table directory and reads the header tables, and leaves the rest until asked; go-text reads and sanitises everything it models. `ParseUse` adds a first cmap lookup, advance and outline, so deferred work is counted.
- **Cmap, Advance, Outline:** every glyph of a text on a warm face. Outlines are at font units; onefont draws into a reused `Path`, the competitors return their own segment slices.
- **Bidi:** resolve a paragraph and list its runs in visual order. x/text has no reset on `Paragraph`, so each call uses a new one.
- **Segment:** whole-text boundaries; onefont appends into a reused slice, uniseg is driven by its `First…InString` functions. x/text has no line or grapheme segmentation, so only uniseg is compared.

`b.SetBytes` is UTF-8 bytes for shaping, bidi and segmentation, font bytes for `Parse`, and glyphs or runes for the per-glyph rows.

## Running

```
cd bench
go test .            # correctness
./run.sh             # all groups into ./out (benchstat-ready); COUNT, PROCS, BENCHTIME, OUT override
```

Fonts and their licences: `testdata/README.md`. Numbers depend on the machine; every published table carries its CPU, cores, load and Go version (`run.sh` records them in `out/env.txt`).

The module needs Go 1.26 or newer (the competitors' current releases require it); the library itself stays at Go 1.24.
