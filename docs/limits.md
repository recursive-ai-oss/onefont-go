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
`ErrInvalidArgument` or `ErrNotFound`. Library code opens no files, uses no
network and runs no programs.
