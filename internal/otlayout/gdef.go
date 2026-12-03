package otlayout

import "recursiveai.org/go/onefont/internal/varstore"

// GDEF is a parsed Glyph Definition table header. A nil *GDEF is valid and
// means the font has none.
type GDEF struct {
	data         []byte
	glyphClasses []byte
	markAttach   []byte
	markSets     []byte          // MarkGlyphSetsTable
	varStore     *varstore.Store // GDEF 1.3 item variation store, or nil
}

// ParseGDEF reads the GDEF header. It returns nil for a table too short to
// hold one or with an unknown major version.
func ParseGDEF(data []byte) *GDEF {
	if len(data) < 12 || u16(data, 0) != 1 {
		return nil
	}
	g := &GDEF{data: data}
	g.glyphClasses = subAt(data, 4)
	g.markAttach = subAt(data, 10)
	if u16(data, 2) >= 2 {
		g.markSets = subAt(data, 12)
	}
	if u16(data, 2) >= 3 && len(data) >= 18 {
		// GDEF 1.3: Offset32 to the ItemVariationStore that GPOS device
		// tables in VariationIndex format refer to.
		if o := u32(data, 14); o != 0 && o < len(data) {
			if s, err := varstore.Parse(data[o:]); err == nil {
				g.varStore = s
			}
		}
	}
	return g
}

// VarStore returns the table's item variation store, nil when it has none.
func (g *GDEF) VarStore() *varstore.Store {
	if g == nil {
		return nil
	}
	return g.varStore
}

// HasGlyphClasses reports whether the font defines glyph classes.
func (g *GDEF) HasGlyphClasses() bool { return g != nil && g.glyphClasses != nil }

// GDEF glyph classes.
const (
	ClassBase      = 1
	ClassLigature  = 2
	ClassMark      = 3
	ClassComponent = 4
)

// GlyphClass returns the GDEF glyph class of gid, 0 when undefined.
func (g *GDEF) GlyphClass(gid uint32) int {
	if g == nil {
		return 0
	}
	return classOf(g.glyphClasses, gid)
}

// MarkAttachClass returns gid's mark attachment class, 0 when undefined.
func (g *GDEF) MarkAttachClass(gid uint32) int {
	if g == nil {
		return 0
	}
	return classOf(g.markAttach, gid)
}

// InMarkSet reports whether gid is in mark glyph set number set.
func (g *GDEF) InMarkSet(set int, gid uint32) bool {
	if g == nil || g.markSets == nil {
		return false
	}
	if u16(g.markSets, 0) != 1 || set < 0 || set >= u16(g.markSets, 2) {
		return false
	}
	o := u32(g.markSets, 4+4*set)
	if o == 0 {
		return false
	}
	return coverageIndex(sub(g.markSets, o), gid) >= 0
}

// Glyph property bits kept per glyph in Buffer.Props. The low class bits use
// the same values as the LookupFlag ignore bits, so one mask tests both.
const (
	PropBase      uint32 = 0x02
	PropLigature  uint32 = 0x04
	PropMark      uint32 = 0x08
	PropClassMask uint32 = 0x0E

	PropSubstituted uint32 = 0x10 // produced by a substitution
	PropLigated     uint32 = 0x20 // produced by a ligature substitution
	PropMultiplied  uint32 = 0x40 // one of several glyphs from a multiple substitution

	// PropLigatureSubst marks a glyph a ligature lookup produced, including a
	// base and marks ligated into the base, which PropLigated leaves out.
	PropLigatureSubst uint32 = 0x80

	// Set by the shaper from the character the glyph came from.
	PropDefaultIgnorable uint32 = 0x100
	PropZWNJ             uint32 = 0x200
	PropZWJ              uint32 = 0x400

	// PropSpacingMark marks a spacing or enclosing mark (Unicode Mc, Me) in a
	// face without GDEF glyph classes. Lookups treat it as a mark, but it keeps
	// its advance.
	PropSpacingMark uint32 = 0x800

	propAttachShift = 16 // mark attachment class, 8 bits
	propAttachMask  = uint32(0xFF) << propAttachShift
)

// classProps converts a GDEF glyph class to property bits, adding the mark
// attachment class for marks.
func (g *GDEF) classProps(gid uint32) uint32 {
	var p uint32
	switch g.GlyphClass(gid) {
	case ClassBase:
		p = PropBase
	case ClassLigature:
		p = PropLigature
	case ClassMark:
		p = PropMark | uint32(g.MarkAttachClass(gid)&0xFF)<<propAttachShift
	}
	return p
}
