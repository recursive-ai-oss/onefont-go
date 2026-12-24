package onefont

import (
	"iter"
	"unicode/utf16"
)

// NameID identifies a name table string.
type NameID uint16

// Common name IDs (OpenType name table, "Name IDs").
const (
	NameCopyright     NameID = 0
	NameFamily        NameID = 1
	NameSubfamily     NameID = 2
	NameUniqueID      NameID = 3
	NameFull          NameID = 4
	NameVersion       NameID = 5
	NamePostScript    NameID = 6
	NameTypoFamily    NameID = 16
	NameTypoSubfamily NameID = 17
	NameWWSFamily     NameID = 21
	NameWWSSubfamily  NameID = 22
)

// Platform IDs of name records (OpenType name table, platformID), as in
// [NameRecord.Platform].
const (
	PlatformUnicode   = 0
	PlatformMacintosh = 1
	PlatformWindows   = 3
)

// NameRecord is one entry of the name table with its string decoded to UTF-8.
type NameRecord struct {
	Platform, Encoding, Language int
	ID                           NameID
	Value                        string
}

type rawName struct {
	platform, encoding, language, id int
	str                              []byte
	off                              int // of str, in the name table
}

// nameRecords walks the name table's records and yields those whose string
// lies inside the table. Count and offsets are clamped to the table.
func (f *Face) nameRecords() iter.Seq[rawName] {
	return func(yield func(rawName) bool) {
		t := f.name
		if len(t) < 6 {
			return
		}
		count := min(u16(t, 2), (len(t)-6)/12)
		storage := u16(t, 4)
		for i := range count {
			r := 6 + 12*i
			off, n := storage+u16(t, r+10), u16(t, r+8)
			if !have(t, off, n) {
				continue
			}
			rec := rawName{u16(t, r), u16(t, r+2), u16(t, r+4), u16(t, r+6), t[off : off+n], off}
			if !yield(rec) {
				return
			}
		}
	}
}

// NameRecords yields every readable name record in table order. Records
// whose platform and encoding have no decoder here (anything but Unicode,
// Windows Unicode and Macintosh Roman) are skipped. Strings that are invalid
// UTF-16 decode with U+FFFD in place of the bad unit. Records may share a
// string, which is decoded once; a table whose records point at different,
// overlapping strings of more than eight times its own size has the records
// past that left out.
func (f *Face) NameRecords() iter.Seq[NameRecord] {
	return func(yield func(NameRecord) bool) {
		names := f.nameDecoder()
		for r := range f.nameRecords() {
			s, ok := names.decode(r)
			if !ok {
				continue
			}
			if !yield(NameRecord{r.platform, r.encoding, r.language, NameID(r.id), s}) {
				return
			}
		}
	}
}

// nameDecoder decodes the strings of one walk over the name table. Each
// string is decoded once, and the bytes of different strings are counted.
type nameDecoder struct {
	seen map[nameString]string
	left int // bytes still to decode
}

type nameString struct {
	off, len int
	mac      bool
}

func (f *Face) nameDecoder() nameDecoder {
	return nameDecoder{left: 8*len(f.name) + 1<<16}
}

func (d *nameDecoder) decode(r rawName) (string, bool) {
	if r.platform == PlatformMacintosh && r.encoding != 0 ||
		r.platform == PlatformWindows && r.encoding != 0 && r.encoding != 1 && r.encoding != 10 ||
		r.platform != PlatformUnicode && r.platform != PlatformWindows && r.platform != PlatformMacintosh {
		return "", false
	}
	k := nameString{r.off, len(r.str), r.platform == PlatformMacintosh}
	if s, ok := d.seen[k]; ok {
		return s, true
	}
	if len(r.str) > d.left {
		return "", false
	}
	s, ok := decodeName(r)
	if ok {
		d.left -= len(r.str)
		if d.seen == nil {
			d.seen = make(map[nameString]string)
		}
		d.seen[k] = s
	}
	return s, ok
}

// names returns what [Face.Name] returns for each id in want, in one walk over
// the table.
func (f *Face) names(want map[NameID]bool) map[NameID]string {
	dec := f.nameDecoder()
	out := make(map[NameID]string, len(want))
	rank := make(map[NameID]int, len(want))
	for r := range f.nameRecords() {
		id := NameID(r.id)
		if !want[id] {
			continue
		}
		n := nameRank(r)
		if best, ok := rank[id]; ok && n >= best {
			continue
		}
		if s, ok := dec.decode(r); ok {
			out[id], rank[id] = s, n
		}
	}
	return out
}

// Name returns the string for id, or "" when the font has none. It prefers
// the Windows record in US English (language 0x409), then the Macintosh
// Roman English record, then any Windows record, any Unicode-platform record
// and any Macintosh record, taking the first in table order within a class.
func (f *Face) Name(id NameID) string {
	best, bestRank := "", 99
	for r := range f.nameRecords() {
		if r.id != int(id) {
			continue
		}
		rank := nameRank(r)
		if rank >= bestRank {
			continue
		}
		if s, ok := decodeName(r); ok {
			best, bestRank = s, rank
			if rank == 0 {
				break
			}
		}
	}
	return best
}

func nameRank(r rawName) int {
	switch {
	case r.platform == PlatformWindows && r.language == 0x409:
		return 0
	case r.platform == PlatformMacintosh && r.language == 0:
		return 1
	case r.platform == PlatformWindows:
		return 2
	case r.platform == PlatformUnicode:
		return 3
	}
	return 4
}

// Family returns the typographic family (name ID 16), else the family (ID 1).
func (f *Face) Family() string {
	if s := f.Name(NameTypoFamily); s != "" {
		return s
	}
	return f.Name(NameFamily)
}

// Subfamily returns the typographic subfamily (name ID 17), else ID 2.
func (f *Face) Subfamily() string {
	if s := f.Name(NameTypoSubfamily); s != "" {
		return s
	}
	return f.Name(NameSubfamily)
}

// FullName returns name ID 4.
func (f *Face) FullName() string { return f.Name(NameFull) }

// PostScriptName returns name ID 6.
func (f *Face) PostScriptName() string { return f.Name(NamePostScript) }

func decodeName(r rawName) (string, bool) {
	switch r.platform {
	case PlatformUnicode, PlatformWindows:
		// Windows encodings 0 (symbol), 1 (Unicode BMP) and 10 (UCS-4) store
		// UTF-16BE; Unicode-platform names are UTF-16BE throughout.
		if r.platform == PlatformWindows && r.encoding != 0 && r.encoding != 1 && r.encoding != 10 {
			return "", false
		}
		u := make([]uint16, len(r.str)/2)
		for i := range u {
			u[i] = uint16(r.str[2*i])<<8 | uint16(r.str[2*i+1])
		}
		return string(utf16.Decode(u)), true
	case PlatformMacintosh:
		if r.encoding != 0 {
			return "", false
		}
		out := make([]rune, len(r.str))
		for i, c := range r.str {
			if c < 0x80 {
				out[i] = rune(c)
			} else {
				out[i] = macRoman[c-0x80]
			}
		}
		return string(out), true
	}
	return "", false
}

// macRoman maps bytes 0x80 to 0xFF of the Macintosh Roman encoding.
var macRoman = [128]rune([]rune("" +
	"ÄÅÇÉÑÖÜáàâäãåçéè" +
	"êëíìîïñóòôöõúùûü" +
	"†°¢£§•¶ß®©™´¨≠ÆØ" +
	"∞±≤≥¥µ∂∑∏π∫ªºΩæø" +
	"¿¡¬√ƒ≈∆«»…\u00a0ÀÃÕŒœ" +
	"–—“”‘’÷◊ÿŸ⁄€‹›ﬁﬂ" +
	"‡·‚„‰ÂÊÁËÈÍÎÏÌÓÔ" +
	"\uf8ffÒÚÛÙıˆ˜¯˘˙˚¸˝˛ˇ"))
