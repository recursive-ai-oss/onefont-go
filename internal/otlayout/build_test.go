package otlayout

import "encoding/binary"

// Helpers that assemble small layout tables for tests.

// ref is the offset of block i, measured from the start of the table being
// assembled.
type ref int

// asm lays out 16-bit words (ints, or refs to blocks) followed by blocks.
func asm(words []any, blocks ...[]byte) []byte {
	pos := make([]int, len(blocks))
	off := 2 * len(words)
	for i, b := range blocks {
		pos[i] = off
		off += len(b)
	}
	out := make([]byte, 0, off)
	for _, w := range words {
		var v int
		switch x := w.(type) {
		case int:
			v = x
		case ref:
			v = pos[x]
		}
		out = binary.BigEndian.AppendUint16(out, uint16(v))
	}
	for _, b := range blocks {
		out = append(out, b...)
	}
	return out
}

func be(vals ...int) []byte {
	var out []byte
	for _, v := range vals {
		out = binary.BigEndian.AppendUint16(out, uint16(v))
	}
	return out
}

// cov1 is a format 1 coverage table.
func cov1(gids ...int) []byte { return be(append([]int{1, len(gids)}, gids...)...) }

// cls2 is a format 2 class definition from (start, end, class) triples.
func cls2(triples ...int) []byte {
	return be(append([]int{2, len(triples) / 3}, triples...)...)
}

type testLookup struct {
	typ, flag, markSet int
	subs               [][]byte
}

type testFeature struct {
	tag     string
	lookups []int
}

// layoutTable assembles a GSUB or GPOS table with one script (DFLT, default
// language system) listing every feature.
func layoutTable(feats []testFeature, lookups []testLookup) []byte {
	// Lookups.
	var lkBlocks [][]byte
	for _, l := range lookups {
		words := []any{l.typ, l.flag, len(l.subs)}
		for i := range l.subs {
			words = append(words, ref(i))
		}
		if l.flag&0x10 != 0 {
			words = append(words, l.markSet)
		}
		lkBlocks = append(lkBlocks, asm(words, l.subs...))
	}
	lw := []any{len(lookups)}
	for i := range lookups {
		lw = append(lw, ref(i))
	}
	lookupList := asm(lw, lkBlocks...)
	// Features.
	var fBlocks [][]byte
	for _, f := range feats {
		w := []any{0, len(f.lookups)}
		for _, l := range f.lookups {
			w = append(w, l)
		}
		fBlocks = append(fBlocks, asm(w))
	}
	featureList := make([]byte, 2+6*len(feats))
	binary.BigEndian.PutUint16(featureList, uint16(len(feats)))
	off := len(featureList)
	for i, f := range feats {
		copy(featureList[2+6*i:], f.tag)
		binary.BigEndian.PutUint16(featureList[2+6*i+4:], uint16(off))
		off += len(fBlocks[i])
	}
	for _, b := range fBlocks {
		featureList = append(featureList, b...)
	}
	// Script list: DFLT with a default language system.
	lsw := []any{0, 0xFFFF, len(feats)}
	for i := range feats {
		lsw = append(lsw, i)
	}
	langSys := asm(lsw)
	script := asm([]any{ref(0), 0}, langSys)
	scriptList := make([]byte, 8)
	binary.BigEndian.PutUint16(scriptList, 1)
	copy(scriptList[2:], "DFLT")
	binary.BigEndian.PutUint16(scriptList[6:], 8)
	scriptList = append(scriptList, script...)

	hdr := []any{1, 0, 10, 10 + len(scriptList), 10 + len(scriptList) + len(featureList)}
	out := asm(hdr)
	out = append(out, scriptList...)
	out = append(out, featureList...)
	out = append(out, lookupList...)
	return out
}

// gdefTable assembles a GDEF 1.2 table.
func gdefTable(glyphClasses, markAttach []byte, markSets ...[]byte) []byte {
	words := []any{1, 2, 0, 0, 0, 0, 0}
	var blocks [][]byte
	if glyphClasses != nil {
		words[2] = ref(len(blocks))
		blocks = append(blocks, glyphClasses)
	}
	if markAttach != nil {
		words[5] = ref(len(blocks))
		blocks = append(blocks, markAttach)
	}
	if len(markSets) > 0 {
		sb := markSets
		// Coverage offsets are 32-bit.
		start := 4 + 4*len(markSets)
		set := make([]byte, 4, 4+4*len(markSets))
		binary.BigEndian.PutUint16(set, 1)
		binary.BigEndian.PutUint16(set[2:], uint16(len(markSets)))
		off := start
		for _, m := range sb {
			set = binary.BigEndian.AppendUint32(set, uint32(off))
			off += len(m)
		}
		for _, m := range sb {
			set = append(set, m...)
		}
		words[6] = ref(len(blocks))
		blocks = append(blocks, set)
	}
	return asm(words, blocks...)
}
