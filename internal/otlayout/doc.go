// Package otlayout applies OpenType layout tables (GSUB, GPOS and GDEF) to a
// glyph buffer.
//
// It works on raw table bytes: every offset and count is checked against the
// table before use, and no input makes it panic or run without bound. A
// shaper builds a [Plan] from the font's tables, a script, a language and a
// feature list, sets up a [Buffer], and calls [Plan.ApplyGSUB], supplies
// advances, then calls [Plan.ApplyGPOS]. Script-specific shapers hook in
// through the per-glyph masks and the pause callbacks between lookup stages.
package otlayout
