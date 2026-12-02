package complexshape

import (
	"slices"
	"testing"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shaping"
	"recursiveai.org/go/onefont/internal/ucd"
)

func allCovered() *shaping.Context {
	return &shaping.Context{Covers: func(rune) bool { return true }}
}

func prepare(t *testing.T, s shaping.Shaper, in ...rune) ([]rune, []int32) {
	t.Helper()
	tx := &shaping.Text{Runes: slices.Clone(in)}
	for i := range in {
		tx.Src = append(tx.Src, int32(i))
	}
	s.Prepare(allCovered(), tx)
	return tx.Runes, tx.Src
}

// glyphs builds a buffer holding the characters, one glyph each, in one
// cluster number, every character its own cluster.
func glyphs(rs ...rune) *otlayout.Buffer {
	b := &otlayout.Buffer{}
	for i, r := range rs {
		b.Add(r, uint32(r), uint32(i))
		b.Syllable[i] = 1
	}
	return b
}

func cps(b *otlayout.Buffer) []rune {
	var out []rune
	for _, c := range b.Cp {
		out = append(out, rune(c))
	}
	return out
}

func TestThaiLaoSplitsSaraAm(t *testing.T) {
	cases := []struct {
		name string
		in   []rune
		want []rune
		src  []int32
	}{
		{"plain", []rune{0xE01, 0xE33}, []rune{0xE01, 0xE4D, 0xE32}, []int32{0, 1, 1}},
		// The ring goes before the tone mark and the above vowel written
		// before the vowel; both parts report the vowel as their origin.
		{"after tone", []rune{0xE01, 0xE48, 0xE33}, []rune{0xE01, 0xE4D, 0xE48, 0xE32}, []int32{0, 2, 1, 2}},
		{"after above vowel and tone", []rune{0xE01, 0xE31, 0xE48, 0xE33}, []rune{0xE01, 0xE4D, 0xE31, 0xE48, 0xE32}, []int32{0, 3, 1, 2, 3}},
		// A below vowel stays next to the base.
		{"after below vowel", []rune{0xE01, 0xE38, 0xE33}, []rune{0xE01, 0xE38, 0xE4D, 0xE32}, []int32{0, 1, 2, 2}},
		{"lao", []rune{0xE81, 0xEC8, 0xEB3}, []rune{0xE81, 0xECD, 0xEC8, 0xEB2}, []int32{0, 2, 1, 2}},
		{"alone", []rune{0xE33}, []rune{0xE4D, 0xE32}, []int32{0, 0}},
		// Marks typed after the vowel keep their own origin.
		{"mark after", []rune{0xE01, 0xE33, 0xE31}, []rune{0xE01, 0xE4D, 0xE32, 0xE31}, []int32{0, 1, 1, 2}},
		// With no base the ring still goes in front of the mark it passes.
		{"no base", []rune{0xE48, 0xE33}, []rune{0xE4D, 0xE48, 0xE32}, []int32{1, 0, 1}},
	}
	for _, c := range cases {
		got, src := prepare(t, NewThaiLao(), c.in...)
		if !slices.Equal(got, c.want) || !slices.Equal(src, c.src) {
			t.Errorf("%s: %x %v, want %x %v", c.name, got, src, c.want, c.src)
		}
	}
}

// The parts of a split SARA AM, the marks the ring passed and the marks
// typed after the vowel all take the cluster of the character before the
// group, and the clusters stay in order.
func TestThaiLaoSaraAmClusters(t *testing.T) {
	cases := []struct {
		name string
		in   []rune
		want []uint32
	}{
		{"plain", []rune{0xE01, 0xE33}, []uint32{0, 0, 0}},
		{"after tone", []rune{0xE01, 0xE48, 0xE33}, []uint32{0, 0, 0, 0}},
		{"mark after", []rune{0xE01, 0xE33, 0xE31}, []uint32{0, 0, 0, 0}},
		{"next syllable", []rune{0xE01, 0xE33, 0xE02}, []uint32{0, 0, 0, 3}},
		{"no base", []rune{0xE48, 0xE33}, []uint32{0, 0, 0}},
	}
	for _, c := range cases {
		sh := NewThaiLao()
		got, src := prepare(t, sh, c.in...)
		b := &otlayout.Buffer{}
		for i, r := range got {
			// The engine's cluster value of a rune: marks continue the
			// cluster before them, anything else starts its own.
			cl := uint32(src[i])
			if shaping.IsMark(c.in[src[i]]) && src[i] > 0 {
				cl = uint32(src[i]) - 1
				for cl > 0 && shaping.IsMark(c.in[cl]) {
					cl--
				}
			}
			b.Add(r, uint32(r), cl*1)
			b.Src[i] = uint32(src[i])
		}
		sh.Setup(allCovered(), nil, b)
		// Compare the shape of the clusters: the values may differ in
		// number, not in grouping.
		for i := range b.Cluster {
			if (b.Cluster[i] == b.Cluster[0]) != (c.want[i] == c.want[0]) {
				t.Errorf("%s: clusters %v, want grouping of %v", c.name, b.Cluster, c.want)
				break
			}
		}
	}
}

func TestMyanmarReorderDocumentExample(t *testing.T) {
	// The pathological cluster of the Myanmar page: kinzi, base, stacked
	// consonant, medials, two pre-base vowels, vowels, anusvara after a
	// below-base vowel.
	in := []rune{0x1004, 0x103A, 0x1039, 0x1000, 0x1039, 0x1000, 0x103B, 0x103C, 0x103D, 0x1031, 0x1031,
		0x102D, 0x102F, 0x1036, 0x102C, 0x1036}
	want := []rune{0x1031, 0x1031, 0x103C, 0x1000, 0x1004, 0x103A, 0x1039, 0x1039, 0x1000, 0x103B, 0x103D,
		0x102D, 0x1036, 0x102F, 0x102C, 0x1036}
	m := NewMyanmar().(*Myanmar)
	b := glyphs(in...)
	m.reorder(b, 0, len(in))
	if got := cps(b); !slices.Equal(got, want) {
		t.Errorf("got %x\nwant %x", got, want)
	}
	for i, c := range b.Cluster {
		if c != 0 {
			t.Errorf("glyph %d has cluster %d, want the whole cluster merged to 0", i, c)
		}
	}
}

func TestKhmerReorder(t *testing.T) {
	cases := []struct{ in, want []rune }{
		// COENG RO goes before the base; the pre-base vowel before that.
		{[]rune{0x1780, 0x17D2, 0x179A}, []rune{0x17D2, 0x179A, 0x1780}},
		{[]rune{0x1780, 0x17D2, 0x179A, 0x17C1}, []rune{0x17C1, 0x17D2, 0x179A, 0x1780}},
		// Other subscripts stay behind the base.
		{[]rune{0x1780, 0x17D2, 0x1781, 0x17C1}, []rune{0x17C1, 0x1780, 0x17D2, 0x1781}},
		{[]rune{0x1780, 0x17B6}, []rune{0x1780, 0x17B6}},
	}
	k := NewKhmer().(*Khmer)
	for _, c := range cases {
		b := glyphs(c.in...)
		k.pauseReorder(b)
		if got := cps(b); !slices.Equal(got, c.want) {
			t.Errorf("%x: got %x, want %x", c.in, got, c.want)
		}
	}
}

func TestUSEReorder(t *testing.T) {
	const ka, pangkon, taling, taling2, cecak = 0xA98F, 0xA9C0, 0xA9BA, 0xA9BB, 0xA981
	cases := []struct {
		name     string
		in, want []rune
	}{
		{"pre-base vowel", []rune{ka, taling}, []rune{taling, ka}},
		// Pre-base glyphs go to the front one after the other, so two of
		// them end up in reverse order.
		{"two pre-base vowels", []rune{ka, taling, taling2}, []rune{taling2, taling, ka}},
		// Nothing moves past an explicit virama.
		{"after virama", []rune{ka, pangkon, ka, taling}, []rune{ka, pangkon, taling, ka}},
		{"vowel modifier stays", []rune{ka, cecak}, []rune{ka, cecak}},
	}
	u := NewUSE().(*USE)
	for _, c := range cases {
		b := glyphs(c.in...)
		u.pauseReorder(b)
		if got := cps(b); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %x, want %x", c.name, got, c.want)
		}
	}
}

func TestUSEDottedCircles(t *testing.T) {
	// A mark with no base gets a dotted circle that shares its cluster; the
	// marks after it join it. A split vowel is decomposed.
	got, src := prepare(t, NewUSE(), 0xA9BA, 0xA982, 'x')
	want := []rune{0x25CC, 0xA9BA, 0xA982, 'x'}
	if !slices.Equal(got, want) || !slices.Equal(src, []int32{0, 0, 1, 2}) {
		t.Errorf("got %x %v, want %x", got, src, want)
	}
	got, _ = prepare(t, NewUSE(), 0x1B13, 0x1B3B) // 1B3B decomposes to 1B3A 1B35
	if !slices.Equal(got, []rune{0x1B13, 0x1B3A, 0x1B35}) {
		t.Errorf("split vowel: got %x", got)
	}
}

func TestTibetanDottedCircle(t *testing.T) {
	got, src := prepare(t, NewTibetan(), 0x0F72, 0x0F0B)
	if !slices.Equal(got, []rune{0x25CC, 0x0F72, 0x0F0B}) || !slices.Equal(src, []int32{0, 0, 1}) {
		t.Errorf("got %x %v", got, src)
	}
	got, _ = prepare(t, NewTibetan(), 0x0F40, 0x0F72)
	if !slices.Equal(got, []rune{0x0F40, 0x0F72}) {
		t.Errorf("a stack with a base got %x", got)
	}
}

// Chakma and Cham take below-base vowels before above-base ones; every other
// script takes them the other way round, so the same pair is one cluster in
// one order and a broken cluster in the other.
func TestUSEVowelOrderPerScript(t *testing.T) {
	const ka, above, below = 0x11108, 0x11127, 0x11131
	cases := []struct {
		script ucd.Script
		in     []rune
		want   int // dotted circles inserted
	}{
		{ucd.Script_Cakm, []rune{ka, below, above}, 0},
		{ucd.Script_Cakm, []rune{ka, above, below}, 1},
		{ucd.Script_Java, []rune{ka, above, below}, 0},
		{ucd.Script_Java, []rune{ka, below, above}, 1},
	}
	for _, c := range cases {
		ctx := allCovered()
		ctx.Script = c.script
		tx := &shaping.Text{Runes: slices.Clone(c.in), Src: []int32{0, 1, 2}}
		NewUSE().Prepare(ctx, tx)
		if got := len(tx.Runes) - len(c.in); got != c.want {
			t.Errorf("%v %x: %d dotted circles, want %d", c.script, c.in, got, c.want)
		}
	}
}
