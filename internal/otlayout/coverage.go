package otlayout

// coverageIndex returns the coverage index of gid in a Coverage table
// (OpenType common table formats, Coverage), or -1 when gid is not covered.
// Both formats are sorted, so lookup is a binary search.
func coverageIndex(cov []byte, gid uint32) int {
	if len(cov) < 4 {
		return -1
	}
	n := u16(cov, 2)
	switch u16(cov, 0) {
	case 1:
		if 4+2*n > len(cov) {
			n = (len(cov) - 4) / 2
		}
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			g := uint32(u16(cov, 4+2*m))
			switch {
			case gid < g:
				hi = m
			case gid > g:
				lo = m + 1
			default:
				return m
			}
		}
	case 2:
		if 4+6*n > len(cov) {
			n = (len(cov) - 4) / 6
		}
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			r := 4 + 6*m
			switch {
			case gid < uint32(u16(cov, r)):
				hi = m
			case gid > uint32(u16(cov, r+2)):
				lo = m + 1
			default:
				return u16(cov, r+4) + int(gid) - u16(cov, r)
			}
		}
	}
	return -1
}

// classOf returns the class of gid in a ClassDef table, 0 when absent.
func classOf(cd []byte, gid uint32) int {
	if len(cd) < 4 {
		return 0
	}
	switch u16(cd, 0) {
	case 1:
		start := uint32(u16(cd, 2))
		n := u16(cd, 4)
		if gid < start || gid-start >= uint32(n) {
			return 0
		}
		return u16(cd, 6+2*int(gid-start))
	case 2:
		n := u16(cd, 2)
		if 4+6*n > len(cd) {
			n = (len(cd) - 4) / 6
		}
		lo, hi := 0, n
		for lo < hi {
			m := int(uint(lo+hi) >> 1)
			r := 4 + 6*m
			switch {
			case gid < uint32(u16(cd, r)):
				hi = m
			case gid > uint32(u16(cd, r+2)):
				lo = m + 1
			default:
				return u16(cd, r+4)
			}
		}
	}
	return 0
}
