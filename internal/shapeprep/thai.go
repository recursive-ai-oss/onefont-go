package shapeprep

// ThaiLaoPrepare rewrites text for the Thai and Lao shapers and returns the
// extended dst and srcIdx (when srcIdx is non-nil, the index in text of the
// character each output character came from).
//
// It follows the AM entry of Microsoft's Thai and Lao script development
// documents ("The AM character needs to be broken into two glyphs and some
// reordering might be required so that the ring is the base glyph"):
//
//   - SARA AM (U+0E33, U+0EB3) becomes NIKHAHIT (U+0E4D, U+0ECD) followed by
//     SARA AA (U+0E32, U+0EB2);
//   - when tone marks (U+0E48 to U+0E4B, U+0EC8 to U+0ECB) precede the SARA AM,
//     the nikhahit moves in front of them, so that the ring sits on the base
//     and the tone mark above it.
//
// Other characters are copied. Both outputs of a SARA AM map to its index.
func ThaiLaoPrepare(dst []rune, srcIdx []int32, text []rune) ([]rune, []int32) {
	want := srcIdx != nil
	base, sbase := len(dst), len(srcIdx)
	for i, r := range text {
		if r != 0x0E33 && r != 0x0EB3 {
			dst = append(dst, r)
			if want {
				srcIdx = append(srcIdx, int32(i))
			}
			continue
		}
		nikhahit, aa := rune(0x0E4D), rune(0x0E32)
		if r == 0x0EB3 {
			nikhahit, aa = 0x0ECD, 0x0EB2
		}
		// The nikhahit goes before the tone marks written just before.
		at := len(dst)
		for at > base && isThaiLaoTone(dst[at-1]) {
			at--
		}
		dst = append(dst, 0)
		copy(dst[at+1:], dst[at:])
		dst[at] = nikhahit
		dst = append(dst, aa)
		if want {
			srcIdx = append(srcIdx, 0)
			k := sbase + (at - base)
			copy(srcIdx[k+1:], srcIdx[k:])
			srcIdx[k] = int32(i)
			srcIdx = append(srcIdx, int32(i))
		}
	}
	return dst, srcIdx
}

func isThaiLaoTone(r rune) bool {
	return (r >= 0x0E48 && r <= 0x0E4B) || (r >= 0x0EC8 && r <= 0x0ECB)
}
