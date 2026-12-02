package onefont

// Big-endian readers over untrusted bytes. Each returns zero when the read
// would leave the slice, so a caller that has not checked a length first still
// cannot panic; parsers that must tell "zero" from "missing" check lengths up
// front with have.

func have(b []byte, off, n int) bool {
	return off >= 0 && n >= 0 && off <= len(b) && n <= len(b)-off
}

func u8(b []byte, off int) int {
	if off < 0 || off >= len(b) {
		return 0
	}
	return int(b[off])
}

func u16(b []byte, off int) int {
	if !have(b, off, 2) {
		return 0
	}
	return int(b[off])<<8 | int(b[off+1])
}

func i16(b []byte, off int) int { return int(int16(u16(b, off))) }

func u24(b []byte, off int) int {
	if !have(b, off, 3) {
		return 0
	}
	return int(b[off])<<16 | int(b[off+1])<<8 | int(b[off+2])
}

func u32(b []byte, off int) int {
	if !have(b, off, 4) {
		return 0
	}
	return int(uint32(b[off])<<24 | uint32(b[off+1])<<16 | uint32(b[off+2])<<8 | uint32(b[off+3]))
}

func i32(b []byte, off int) int { return int(int32(u32(b, off))) }
