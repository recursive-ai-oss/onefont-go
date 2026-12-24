# Limits and untrusted input

Fonts and text are treated as hostile. Nothing a font or a text contains makes
a function panic or run without bound: every offset and count is checked
against its table, outline and charstring interpreters bound their stack and
nesting, composite glyphs detect cycles, variation data bounds its region and
tuple counts, and shaping keeps work, nesting and growth budgets. A lookup
that would exceed a budget stops being applied and the result is a valid run;
a request whose result would outgrow the absolute growth limit, or a text over
1 GiB, returns an error that wraps `ErrLimit`; so does font data over the size
limit of `Parse` (1 GiB, `WithMaxFileSize` changes it). Other errors wrap
`ErrInvalidFont`, `ErrUnsupportedFormat`, `ErrFaceIndex`, `ErrGlyphID`,
`ErrInvalidArgument` or `ErrNotFound`.

What a font can ask for by pointing at the same bytes many times is bounded:

| Bound | Value | Above it |
|---|---|---|
| Glyph programs run for shaping, per face or instance (charstring operators; TrueType points and gvar data read; HVAR regions) | 67 million | glyphs not yet worked out keep the default advance and have no box |
| gvar points processed for one outline, composite components included | 4 million | `ErrInvalidFont` |
| Ligatures one glyph is tried against on the plain-run path | 1,024 | the run takes the general path, which has a budget |
| Work per glyph of a run that a table's lookup count adds to the budget | 2048 | lookups stop being applied |
| `morx` transitions and glyphs moved, per run | 1024 per glyph plus 65,536 | the remaining machines do not run |
| Lookups in one plan | 8192 | the rest are not applied |
| Feature variation records and conditions read | 65,536 | no substitution of features |
| Work and growth of all runs of one `ShapeText` or `ShapeRuns` call | those of one run of all its glyphs | as for one run: lookups stop being applied; `ErrLimit` for growth |
| Glyphs one call may add, all runs together | 7 per character plus 256, at most the larger of 2^20 and twice the text length; one run alone adds at most 2^20 | `ErrLimit` (`morx` insertions are left out) |
| Work of one table in one call, glyphs walked by its lookups included | the larger of 2^28 (268 million) and 384 per glyph of the text | lookups stop being applied |
| Variation regions summed by one call for the `GPOS` deltas of rows of more than 64 regions | 2^26 (67 million) | further such deltas are left out |
| CFF operators of one glyph, a `roll` counting one for each value it moves | 2^18 (262,144) | `ErrInvalidFont` |
| Lookup indices read from features for one plan | 2^18 | further indices are not read |
| Subtables listed by one table's planned lookups | 2^18 | further lookups are not applied |
| Glyphs reordered in one syllable | 256 | a longer syllable keeps the order of the text |
| Font and Private DICT bytes of one CFF table, a DICT named again not counted | twice the table plus 64 KiB | `ErrInvalidFont` |
| Variation regions read by one `Colors.Walk` | 67 million | `ErrLimit` |
| Bytes of different name strings decoded in one walk of the table | 8 times the table plus 64 KiB | further records are left out | Library code opens no files, uses no
network and runs no programs.
