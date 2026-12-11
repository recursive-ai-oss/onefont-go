package onefont

import (
	"encoding/binary"

	"recursiveai.org/go/onefont/internal/otlayout"
)

// Feature requests for faces that shape through the AAT morx table. The
// OpenType feature tags a caller passes ([WithFeatures]) are mapped to the
// feature type and selector pairs of Apple's font feature registry, and the
// morx chains then turn their subtables on or off through their feature
// tables (Apple TrueType Reference Manual, "The 'morx' table").

const (
	tagFeat Tag = 'f'<<24 | 'e'<<16 | 'a'<<8 | 't'

	maxAATRequests = 64
)

// aatMapping is the registry setting an OpenType feature stands for. A
// feature of a nonexclusive type is switched on with selector on and off
// with selector off (on+1); one of an exclusive type has no off selector, so
// switching it off asks for the type's default selector, which the font's
// feat table names (off is the fallback when the font has no feat table).
type aatMapping struct {
	tag     Tag
	typ     uint16
	on, off int32 // -1: no such request
}

var aatMappings = [...]aatMapping{
	// Ligatures (type 1, nonexclusive).
	{MakeTag("rlig"), 1, 0, 1},
	{MakeTag("liga"), 1, 2, 3},
	{MakeTag("dlig"), 1, 4, 5},
	{MakeTag("clig"), 1, 18, 19},
	{MakeTag("hlig"), 1, 20, 21},
	// Letter and number forms (exclusive types).
	{MakeTag("smcp"), 37, 1, 0},
	{MakeTag("pcap"), 37, 2, 0},
	{MakeTag("c2sc"), 38, 1, 0},
	{MakeTag("c2pc"), 38, 2, 0},
	{MakeTag("onum"), 21, 0, 1},
	{MakeTag("lnum"), 21, 1, 0},
	{MakeTag("tnum"), 6, 0, 1},
	{MakeTag("pnum"), 6, 1, 0},
	{MakeTag("frac"), 11, 2, 0},
	{MakeTag("afrc"), 11, 1, 0},
	{MakeTag("sups"), 10, 1, 0},
	{MakeTag("subs"), 10, 2, 0},
	{MakeTag("sinf"), 10, 4, 0},
	{MakeTag("ordn"), 10, 3, 0},
	// Alternates and extras (nonexclusive).
	{MakeTag("calt"), 36, 0, 1},
	{MakeTag("swsh"), 36, 2, 3},
	{MakeTag("cswh"), 36, 4, 5},
	{MakeTag("zero"), 14, 4, 5},
	{MakeTag("case"), 33, 0, 1},
	{MakeTag("cpsp"), 33, 2, 3},
	{MakeTag("ruby"), 28, 2, 3},
	{MakeTag("ital"), 32, 2, 3},
	{MakeTag("mgrk"), 15, 10, 11},
	{MakeTag("vert"), 4, 0, 1},
	{MakeTag("vrt2"), 4, 0, 1},
	// East Asian forms and widths (exclusive).
	{MakeTag("trad"), 20, 0, -1},
	{MakeTag("smpl"), 20, 1, 0},
	{MakeTag("jp78"), 20, 2, 0},
	{MakeTag("jp83"), 20, 3, 0},
	{MakeTag("jp90"), 20, 4, 0},
	{MakeTag("expt"), 20, 10, 0},
	{MakeTag("jp04"), 20, 11, 0},
	{MakeTag("hojo"), 20, 12, 0},
	{MakeTag("nlck"), 20, 13, 0},
	{MakeTag("tnam"), 20, 14, 0},
	{MakeTag("pwid"), 22, 0, 0},
	{MakeTag("hwid"), 22, 2, 0},
	{MakeTag("twid"), 22, 3, 0},
	{MakeTag("qwid"), 22, 4, 0},
}

// aatMap finds the registry setting of an OpenType feature tag: the
// stylistic sets ss01 to ss20 are type 35 with selector 2n, and the rest come
// from the table above.
func aatMap(tag Tag) (aatMapping, bool) {
	b := [4]byte{byte(tag >> 24), byte(tag >> 16), byte(tag >> 8), byte(tag)}
	if b[0] == 's' && b[1] == 's' && b[2] >= '0' && b[2] <= '9' && b[3] >= '0' && b[3] <= '9' {
		if n := int32(b[2]-'0')*10 + int32(b[3]-'0'); n >= 1 && n <= 20 {
			return aatMapping{tag, 35, 2 * n, 2*n + 1}, true
		}
	}
	for i := range aatMappings {
		if aatMappings[i].tag == tag {
			return aatMappings[i], true
		}
	}
	return aatMapping{}, false
}

// featDefaults is the part of a face's feat table that requests need: for
// each feature type, whether it is exclusive and which selector is its
// default.
type featDefaults struct {
	typ       uint16
	exclusive bool
	def       uint16
}

// parseFeat reads the feature names of a feat table (version 1): the
// header, one 12-byte entry per feature type, and each type's setting list
// for its default. Entries that do not fit the table are dropped.
func parseFeat(t []byte) []featDefaults {
	if len(t) < 12 || binary.BigEndian.Uint32(t) != 0x00010000 {
		return nil
	}
	n := min(int(binary.BigEndian.Uint16(t[4:])), (len(t)-12)/12)
	out := make([]featDefaults, 0, n)
	for i := range n {
		e := t[12+12*i:]
		nSet := int(binary.BigEndian.Uint16(e[2:]))
		off := int(binary.BigEndian.Uint32(e[4:]))
		flags := binary.BigEndian.Uint16(e[8:])
		fd := featDefaults{typ: binary.BigEndian.Uint16(e), exclusive: flags&0x8000 != 0}
		// 0x4000: the low byte indexes the default setting; otherwise the
		// first setting is the default.
		idx := 0
		if flags&0x4000 != 0 {
			idx = int(flags & 0xFF)
		}
		if idx < nSet && off >= 0 && off <= len(t) && off+4*(idx+1) <= len(t) {
			fd.def = binary.BigEndian.Uint16(t[off+4*idx:])
		}
		out = append(out, fd)
	}
	return out
}

// aatRequests turns the feature settings of one call into registry requests
// appended to dst[:0]. When a tag is set more than once the last setting
// wins, as in OpenType. Tags with no registry setting, and settings beyond
// the first maxAATRequests, are ignored. Value 0 switches a feature off; any
// other value switches it on.
func aatRequests(dst []otlayout.MorxRequest, features []Feature, feat []featDefaults) []otlayout.MorxRequest {
	dst = dst[:0]
	for i := len(features) - 1; i >= 0 && len(dst) < maxAATRequests; i-- {
		f := features[i]
		dup := false
		for _, g := range features[i+1:] {
			if g.Tag == f.Tag {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		m, ok := aatMap(f.Tag)
		if !ok {
			continue
		}
		sel := m.on
		if f.Value == 0 {
			sel = m.off
			for _, fd := range feat {
				if fd.typ == m.typ && fd.exclusive {
					sel = int32(fd.def)
					break
				}
			}
		}
		if sel >= 0 {
			dst = append(dst, otlayout.MorxRequest{Type: m.typ, Selector: uint16(sel)})
		}
	}
	return dst
}

// featTable returns the default settings of a face's feat table.
func (f *Face) featTable() []featDefaults {
	f.featOnce.Do(func() { f.feat = parseFeat(f.Table(tagFeat)) })
	return f.feat
}
