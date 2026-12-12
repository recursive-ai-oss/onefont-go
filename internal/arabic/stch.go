package arabic

import (
	"math"
	"slices"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shaping"
	"recursiveai.org/go/onefont/internal/ucd"
)

// The Syriac abbreviation mark (U+070F) is drawn over the word after it. A
// font's stch feature replaces it by an odd number of mark glyphs: the first,
// third, fifth and so on are fixed end and middle pieces, the ones between are
// repeating pieces that fill the gaps (Microsoft's "Developing OpenType Fonts
// for Syriac Script", "Stretching Glyph Decomposition"). Finish places those
// pieces: the fixed ones evenly over the width of the word, each gap filled
// with as many copies of its repeating piece as it takes, the copies spread
// to end exactly at the next fixed piece.
const (
	abbreviationMark = 0x070F
	// maxStchPieces bounds the pieces one mark may be cut into, and
	// maxStchCopies the copies of one repeating piece, so that a hostile font
	// or a very long word cannot make the run grow without limit.
	maxStchPieces = 15
	maxStchCopies = 256
	// stchGlyphBudget bounds the glyphs all marks of one run may add, and
	// stchScanBudget the glyphs they may look at to measure their words, plus
	// a share of the run's length each: a run of nothing but abbreviation marks
	// would otherwise cost time quadratic in its length.
	stchGlyphBudget = 4096
	stchScanBudget  = 1 << 16
)

// Finish stretches the pieces of every abbreviation mark.
func (s *Shaper) Finish(c *shaping.Context, b *otlayout.Buffer) {
	if c.Advance == nil {
		return
	}
	s.glyphBudget, s.scanBudget = stchGlyphBudget, stchScanBudget+16*b.Len()
	for i := 0; i < b.Len(); {
		if b.Cp[i] != abbreviationMark {
			i++
			continue
		}
		j := i + 1
		for j < b.Len() && b.Cp[j] == abbreviationMark && b.Cluster[j] == b.Cluster[i] {
			j++
		}
		if k := j - i; k < 3 || k%2 == 0 || k > maxStchPieces {
			i = j
			continue
		}
		i = s.stretch(c, b, i, j)
	}
}

// stretch lays out the pieces b[i:j] of one mark and returns the index after
// the last of them (copies included).
func (s *Shaper) stretch(c *shaping.Context, b *otlayout.Buffer, i, j int) int {
	k := j - i
	// The word the mark covers is what follows it, up to a character that
	// does not join, and only in right-to-left text: HarfBuzz, the reference
	// the shared test data follows, treats the mark as covering nothing in left-to-right
	// text.
	var word int32
	if b.Dir == otlayout.RTL {
		for x := j; x < b.Len(); x++ {
			cp := rune(b.Cp[x])
			if s.scanBudget--; s.scanBudget < 0 || ucd.JoiningTypeOf(cp) == ucd.JT_U && !shaping.IsDefaultIgnorable(cp) {
				break
			}
			word += b.Ax[x]
		}
	}

	var w [maxStchPieces]int32
	var fixed, repeating int32
	for p := range k {
		w[p] = max(c.Advance(b.ID[i+p]), 0)
		if p%2 == 0 {
			fixed += w[p]
		} else {
			repeating += w[p]
		}
	}
	gaps := k / 2
	free := word - fixed // room the gaps share; negative when the word is shorter than the fixed pieces
	span := float64(free) / float64(gaps)
	copies := 1
	if free > 0 && repeating > 0 {
		copies = int((int64(free) + int64(repeating) - 1) / int64(repeating))
		copies = min(copies, maxStchCopies)
		if extra := (copies - 1) * gaps; extra > s.glyphBudget {
			copies = 1
		} else {
			s.glyphBudget -= extra
		}
	}

	// cur is the distance of a piece's start from the start of the word, along
	// the text. The pieces have no advance, so a piece's pen is the end of the
	// word in right-to-left text (where the run is reversed after this) and its
	// start otherwise; either way the piece at cur with width wd is offset by
	// -(cur+wd).
	place := func(at int, cur float64, wd int32) {
		b.Dx[at] = int32(math.Floor(-(cur + float64(wd)) + 0.5))
		b.Dy[at] = 0
		b.Ax[at], b.Ay[at] = 0, 0
	}
	end := j
	if copies == 1 {
		// No room to repeat: the pieces follow one another from the point
		// the free room (or the lack of it) puts the first one at.
		cur := -span
		for p := range k {
			place(i+p, cur, w[p])
			cur += float64(w[p])
		}
	} else {
		at := i
		cur := 0.0
		for p := range k {
			if p%2 == 0 {
				place(at, cur, w[p])
				cur += float64(w[p])
				at++
				continue
			}
			// Copies of the repeating piece go in after it, the first at the
			// end of the fixed piece before it and the last ending where the
			// next fixed piece starts.
			step := math.Ceil((span - float64(w[p])) / float64(copies-1))
			insertCopies(b, at, copies-1)
			for q := range copies {
				place(at+q, cur+float64(q)*step, w[p])
			}
			cur += float64(copies-1)*step + float64(w[p])
			at += copies
		}
		end = at
	}
	if b.Dir != otlayout.RTL {
		// Left-to-right, HarfBuzz lists the pieces last to first.
		reverseGlyphs(b, i, end)
	}
	return end
}

// insertCopies inserts n copies of glyph at right after it, in every
// per-glyph slice.
func insertCopies(b *otlayout.Buffer, at, n int) {
	rep := func(s []uint32) []uint32 { return slices.Insert(s, at+1, slices.Repeat([]uint32{s[at]}, n)...) }
	b.ID, b.Cluster, b.Mask, b.Props, b.Cp, b.Src = rep(b.ID), rep(b.Cluster), rep(b.Mask), rep(b.Props), rep(b.Cp), rep(b.Src)
	b.Syllable = slices.Insert(b.Syllable, at+1, slices.Repeat([]uint8{b.Syllable[at]}, n)...)
	b.LigID = slices.Insert(b.LigID, at+1, slices.Repeat([]uint16{b.LigID[at]}, n)...)
	b.LigComp = slices.Insert(b.LigComp, at+1, slices.Repeat([]uint8{b.LigComp[at]}, n)...)
	rep32 := func(s []int32) []int32 { return slices.Insert(s, at+1, slices.Repeat([]int32{s[at]}, n)...) }
	b.Ax, b.Ay, b.Dx, b.Dy, b.AttachChain = rep32(b.Ax), rep32(b.Ay), rep32(b.Dx), rep32(b.Dy), rep32(b.AttachChain)
	b.AttachType = slices.Insert(b.AttachType, at+1, slices.Repeat([]uint8{b.AttachType[at]}, n)...)
}

// reverseGlyphs reverses b[i:j] in every per-glyph slice.
func reverseGlyphs(b *otlayout.Buffer, i, j int) {
	slices.Reverse(b.ID[i:j])
	slices.Reverse(b.Cluster[i:j])
	slices.Reverse(b.Mask[i:j])
	slices.Reverse(b.Props[i:j])
	slices.Reverse(b.Cp[i:j])
	slices.Reverse(b.Src[i:j])
	slices.Reverse(b.Syllable[i:j])
	slices.Reverse(b.LigID[i:j])
	slices.Reverse(b.LigComp[i:j])
	slices.Reverse(b.Ax[i:j])
	slices.Reverse(b.Ay[i:j])
	slices.Reverse(b.Dx[i:j])
	slices.Reverse(b.Dy[i:j])
	slices.Reverse(b.AttachType[i:j])
	slices.Reverse(b.AttachChain[i:j])
}
