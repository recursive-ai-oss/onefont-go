package arabic

import (
	"slices"
	"testing"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shaping"
)

// A stretching bar as a font cuts it: fixed ends and middle (326, 470, 326
// wide) with a repeating piece (235 wide) in each gap.
var stchWidths = map[uint32]int32{235: 326, 238: 235, 237: 470, 236: 326, 13: 958, 14: 968, 16: 730}

// stchBuffer builds the run of an abbreviation mark followed by letters, in
// logical order, as the lookups leave it.
func stchBuffer(dir otlayout.Direction, letters ...uint32) *otlayout.Buffer {
	b := &otlayout.Buffer{Dir: dir}
	for _, g := range []uint32{235, 238, 237, 238, 236} {
		b.Add(abbreviationMark, g, 0)
	}
	clear(b.Src) // the pieces of one mark all stand for that one character
	for i, g := range letters {
		b.Add(0x712, g, uint32(i+1))
		b.Src[len(b.Src)-1] = uint32(i + 1)
	}
	b.PreparePositions()
	for i, g := range b.ID {
		if i >= 5 {
			b.Ax[i] = stchWidths[g]
		}
	}
	return b
}

func finish(b *otlayout.Buffer) {
	(&Shaper{}).Finish(&shaping.Context{Advance: func(g uint32) int32 { return stchWidths[g] }}, b)
}

// The expected offsets are what HarfBuzz gives for the same fonts: each piece
// sits at -(distance from the start of the word + its width).
func TestStretch(t *testing.T) {
	cases := []struct {
		name    string
		letters []uint32
		ids     []uint32
		dx      []int32
	}{
		// Words narrower than the fixed pieces (1122): one copy of each
		// piece, in a row that starts earlier the narrower the word is.
		{"one letter", []uint32{13}, []uint32{235, 238, 237, 238, 236}, []int32{-408, -643, -1113, -1348, -1674}},
		// Room for two copies of a repeating piece: they spread over the gap.
		{"two letters", []uint32{14, 16}, []uint32{235, 238, 238, 237, 238, 238, 236},
			[]int32{-326, -561, -614, -1084, -1319, -1372, -1698}},
	}
	for _, c := range cases {
		b := stchBuffer(otlayout.RTL, c.letters...)
		finish(b)
		n := len(c.ids)
		if !slices.Equal(b.ID[:n], c.ids) || !slices.Equal(b.Dx[:n], c.dx) {
			t.Errorf("%s:\n ids %v\n dx  %v\nwant %v\n     %v", c.name, b.ID[:n], b.Dx[:n], c.ids, c.dx)
		}
		for i := range n {
			if b.Ax[i] != 0 || b.Cluster[i] != 0 {
				t.Errorf("%s: piece %d has advance %d, cluster %d", c.name, i, b.Ax[i], b.Cluster[i])
			}
		}
		for i := range n {
			if b.Src[i] != 0 {
				t.Errorf("%s: piece %d lost its source index: %d", c.name, i, b.Src[i])
			}
		}
		if len(b.Src) != b.Len() || len(b.Ax) != b.Len() || len(b.AttachChain) != b.Len() || len(b.Syllable) != b.Len() {
			t.Errorf("%s: slices out of step", c.name)
		}
	}
}

// Left to right the mark covers nothing and its pieces come last to first.
func TestStretchLTR(t *testing.T) {
	b := stchBuffer(otlayout.LTR, 13)
	finish(b)
	if want := []uint32{236, 238, 237, 238, 235}; !slices.Equal(b.ID[:5], want) {
		t.Errorf("ids %v, want %v", b.ID[:5], want)
	}
	if want := []int32{-2153, -1827, -1592, -1122, -887}; !slices.Equal(b.Dx[:5], want) {
		t.Errorf("dx %v, want %v", b.Dx[:5], want)
	}
}

// A hostile font must not make a long run grow without bound.
func TestStretchBudget(t *testing.T) {
	letters := make([]uint32, 3000)
	for i := range letters {
		letters[i] = 13
	}
	b := stchBuffer(otlayout.RTL, letters...)
	before := b.Len()
	finish(b)
	if grew := b.Len() - before; grew > stchGlyphBudget {
		t.Errorf("run grew by %d glyphs, budget %d", grew, stchGlyphBudget)
	}
}

func TestLeadingCircle(t *testing.T) {
	ctx := &shaping.Context{Covers: func(r rune) bool { return true }}
	cases := []struct {
		in   []rune
		want []rune
	}{
		{[]rune{0x7EB}, []rune{0x25CC, 0x7EB}},
		{[]rune{0x7EB, 0x7EC}, []rune{0x25CC, 0x7EB, 0x7EC}},
		{[]rune{0x200C, 0x7EB}, []rune{0x200C, 0x25CC, 0x7EB}},
		{[]rune{0x7CA, 0x7EB}, []rune{0x7CA, 0x7EB}},
		{[]rune{' ', 0x7EB}, []rune{' ', 0x7EB}},
		{nil, nil},
	}
	for _, c := range cases {
		txt := &shaping.Text{Runes: slices.Clone(c.in)}
		for i := range c.in {
			txt.Src = append(txt.Src, int32(i))
		}
		insertLeadingCircle(ctx, txt)
		if !slices.Equal(txt.Runes, c.want) || len(txt.Src) != len(txt.Runes) {
			t.Errorf("%U: got %U (src %v), want %U", c.in, txt.Runes, txt.Src, c.want)
		}
	}
	insertLeadingCircle(&shaping.Context{Covers: func(rune) bool { return false }}, &shaping.Text{Runes: []rune{0x7EB}, Src: []int32{0}})
}
