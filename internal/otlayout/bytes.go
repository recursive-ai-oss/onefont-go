package otlayout

// Tag is an OpenType tag: four ASCII bytes, compared as one exact value.
type Tag uint32

// MakeTag packs four bytes into a Tag.
func MakeTag(a, b, c, d byte) Tag {
	return Tag(a)<<24 | Tag(b)<<16 | Tag(c)<<8 | Tag(d)
}

// TagOf packs up to four bytes of s into a Tag, padding with spaces.
func TagOf(s string) Tag {
	var b [4]byte
	for i := range b {
		b[i] = ' '
		if i < len(s) {
			b[i] = s[i]
		}
	}
	return MakeTag(b[0], b[1], b[2], b[3])
}

// String returns the tag as four characters.
func (t Tag) String() string {
	return string([]byte{byte(t >> 24), byte(t >> 16), byte(t >> 8), byte(t)})
}

// The readers below return 0 for any read outside the slice, so a corrupt
// offset yields a harmless value instead of a panic. Loops over counts read
// from the font stay bounded because counts are 16-bit.

func u16(b []byte, off int) int {
	if off < 0 || off+2 > len(b) {
		return 0
	}
	return int(b[off])<<8 | int(b[off+1])
}

func i16(b []byte, off int) int {
	return int(int16(u16(b, off)))
}

func u32(b []byte, off int) int {
	if off < 0 || off+4 > len(b) {
		return 0
	}
	return int(b[off])<<24 | int(b[off+1])<<16 | int(b[off+2])<<8 | int(b[off+3])
}

// sub returns b[off:], or nil when off is outside b.
func sub(b []byte, off int) []byte {
	if off < 0 || off > len(b) {
		return nil
	}
	return b[off:]
}

// subAt reads a 16-bit offset at b[pos] and returns the data it points at,
// measured from base. A zero offset is a null link and yields nil.
func subAt(base []byte, pos int) []byte {
	o := u16(base, pos)
	if o == 0 {
		return nil
	}
	return sub(base, o)
}
