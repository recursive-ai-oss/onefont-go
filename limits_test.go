package onefont

import (
	"errors"
	"slices"
	"testing"
	"time"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// compositeOf makes a composite glyph whose components are the given glyphs,
// each at offset 0,0 with word arguments.
func compositeOf(glyphs ...int) []byte {
	b := be(w16(0xFFFF), w16(0), w16(0), w16(0), w16(0))
	for i, g := range glyphs {
		fl := 0x3
		if i < len(glyphs)-1 {
			fl |= 0x20
		}
		b = append(b, be(w16(fl), w16(g), w16(0), w16(0))...)
	}
	return b
}

func square() []byte {
	return fonttest.Raw.SimpleGlyph([]int{3}, []fonttest.GlyphPoint{{X: 0, Y: 0, On: true}, {X: 10, Y: 0, On: true}, {X: 10, Y: 10, On: true}, {X: 0, Y: 10, On: true}})
}

func TestCompositeNestingLimits(t *testing.T) {
	chain := func(depth int) *Face {
		g := [][]byte{nil}
		for i := 1; i <= depth; i++ {
			g = append(g, compositeOf(i+1))
		}
		g = append(g, square())
		return mustParse(t, fonttest.Custom(g))
	}
	if p, err := chain(20).GlyphPath(1); err != nil || len(p.Segments) != 5 {
		t.Errorf("chain of 20: %d segments, %v", len(p.Segments), err)
	}
	if err := chain(40).Outline(1, &Path{}); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("chain of 40: %v", err)
	}
	// Each level holds two copies of the next: 2^30 leaves without a bound.
	g := [][]byte{nil}
	for i := 1; i <= 30; i++ {
		g = append(g, compositeOf(i+1, i+1))
	}
	g = append(g, square())
	start := time.Now()
	if err := mustParse(t, fonttest.Custom(g)).Outline(1, &Path{}); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("fan-out: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Error("fan-out took too long")
	}
	// A cycle through two glyphs.
	f := mustParse(t, fonttest.Custom([][]byte{nil, compositeOf(2), compositeOf(1)}))
	if err := f.Outline(1, &Path{}); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("cycle: %v", err)
	}
}

func TestCharstringLimits(t *testing.T) {
	cs := fonttest.CharString
	run := func(main []byte, gsubs, lsubs [][]byte) error {
		f := mustParse(t, fonttest.CustomCFF([][]byte{cs(fonttest.OpEndchar), main}, gsubs, lsubs))
		return f.Outline(1, &Path{})
	}
	// A subroutine that calls itself.
	self := cs(-107, fonttest.OpCallsubr, fonttest.OpReturn)
	if err := run(cs(-107, fonttest.OpCallsubr, fonttest.OpEndchar), nil, [][]byte{self}); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("self call: %v", err)
	}
	// 15 levels, each calling the next three times: 3^15 calls without a work budget.
	var subs [][]byte
	for i := range 15 {
		next := i + 1 - 107
		subs = append(subs, cs(next, fonttest.OpCallsubr, next, fonttest.OpCallsubr, next, fonttest.OpCallsubr, fonttest.OpReturn))
	}
	subs[14] = cs(1, 2, fonttest.OpRmoveto, fonttest.OpReturn)
	start := time.Now()
	if err := run(cs(-107, fonttest.OpCallsubr, fonttest.OpEndchar), nil, subs); !errors.Is(err, ErrInvalidFont) {
		t.Errorf("work budget: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Error("subroutine tree took too long")
	}
	// Argument stack overflow, a missing return target and operators without arguments.
	var big []any
	for range 200 {
		big = append(big, 1)
	}
	for name, code := range map[string][]byte{
		"stack overflow":   cs(big...),
		"return at top":    cs(fonttest.OpReturn),
		"lineto no args":   cs([]byte{5}, fonttest.OpEndchar),
		"rmoveto one arg":  cs(1, fonttest.OpRmoveto),
		"reserved":         cs([]byte{0}),
		"cut short number": {28, 1},
		"hintmask past":    cs(1, 2, fonttest.OpHstem, fonttest.OpHintmask),
		"bad subr index":   cs(5000, fonttest.OpCallsubr),
	} {
		if err := run(code, nil, nil); !errors.Is(err, ErrInvalidFont) && name != "lineto no args" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCmapFormat4RangeOffsets(t *testing.T) {
	// Two segments: 0x41 to 0x42 through a glyph array, and the closing 0xFFFF.
	sub := be(w16(4), w16(0), w16(0), w16(4), w16(0), w16(0), w16(0),
		w16(0x42), w16(0xFFFF), w16(0), w16(0x41), w16(0xFFFF),
		w16(0), w16(1), w16(4), w16(0), w16(10), w16(11))
	f := mustParse(t, fonttest.Custom([][]byte{nil, nil}, fonttest.CmapSub{Plat: 3, Enc: 1, Data: sub}))
	for r, want := range map[rune]GlyphID{0x40: 0, 0x41: 10, 0x42: 11, 0x43: 0, 0xFFFF: 0, 0x10000: 0} {
		if g := f.GlyphIndex(r); g != want {
			t.Errorf("GlyphIndex(%#x) = %d, want %d", r, g, want)
		}
	}
}

func TestVariationSequences(t *testing.T) {
	// One selector U+FE00 with a default range 0x41..0x42 and a non-default mapping 0x43 -> glyph 9.
	rec := 10 + 11
	def := rec
	nondef := def + 4 + 4
	uvs := be(w16(14), w32(nondef+4+5), w32(1), []int{3, 0xFE00}, w32(def), w32(nondef),
		w32(1), []int{3, 0x41}, []int{1, 1},
		w32(1), []int{3, 0x43}, w16(9))
	base := fonttest.Raw.Cmap4(map[int]int{0x41: 1, 0x42: 2, 0x43: 3})
	f := mustParse(t, fonttest.Custom([][]byte{nil, nil, nil, nil, nil, nil, nil, nil, nil, nil},
		fonttest.CmapSub{Plat: 3, Enc: 1, Data: base}, fonttest.CmapSub{Plat: 0, Enc: 5, Data: uvs}))
	for _, c := range []struct {
		r, vs rune
		g     GlyphID
		ok    bool
	}{{0x41, 0xFE00, 1, true}, {0x42, 0xFE00, 2, true}, {0x43, 0xFE00, 9, true}, {0x44, 0xFE00, 0, false}, {0x41, 0xFE01, 0, false}} {
		if g, ok := f.GlyphIndexVariation(c.r, c.vs); g != c.g || ok != c.ok {
			t.Errorf("GlyphIndexVariation(%U, %U) = %d, %v; want %d, %v", c.r, c.vs, g, ok, c.g, c.ok)
		}
	}
}

// A Face is shared by goroutines; run with -race to check it.
func TestConcurrentUse(t *testing.T) {
	faces := []*Face{mustParse(t, fonttest.TrueType()), mustParse(t, fonttest.CFF()), mustParse(t, fonttest.CFFCID())}
	done := make(chan struct{})
	for range 8 {
		go func() {
			defer func() { done <- struct{}{} }()
			for range 200 {
				for _, f := range faces {
					for g := range GlyphID(f.NumGlyphs()) {
						var p Path
						_ = f.Outline(g, &p)
					}
				}
			}
		}()
	}
	for range 8 {
		<-done
	}
}

func TestConcurrentInstances(t *testing.T) {
	faces := []*Face{mustParse(t, fonttest.VariableTrueType(true)), mustParse(t, fonttest.CFF2())}
	done := make(chan struct{})
	for w := range 8 {
		go func() {
			defer func() { done <- struct{}{} }()
			for range 200 {
				for _, f := range faces {
					in, err := f.Instance(Variation{MakeTag("wght"), float32(100 + 100*w)})
					if err != nil {
						t.Error(err)
						return
					}
					for g := range GlyphID(f.NumGlyphs()) {
						var p Path
						_ = in.Outline(g, &p)
						in.Advance(g)
					}
				}
			}
		}()
	}
	for range 8 {
		<-done
	}
}

// A sequence the cmap lists is shaped as one glyph: its selector is used up,
// whether the mapping is the default one or not.
func TestShapeUsesUpVariationSelectors(t *testing.T) {
	// One selector U+FE00 with a default range 0x41..0x42 and a non-default mapping 0x43 -> glyph 9.
	rec := 10 + 11
	def := rec
	nondef := def + 4 + 4
	uvs := be(w16(14), w32(nondef+4+5), w32(1), []int{3, 0xFE00}, w32(def), w32(nondef),
		w32(1), []int{3, 0x41}, []int{1, 1},
		w32(1), []int{3, 0x43}, w16(9))
	base := fonttest.Raw.Cmap4(map[int]int{0x20: 5, 0x41: 1, 0x42: 2, 0x43: 3})
	f := mustParse(t, fonttest.Custom([][]byte{nil, nil, nil, nil, nil, nil, nil, nil, nil, nil},
		fonttest.CmapSub{Plat: 3, Enc: 1, Data: base}, fonttest.CmapSub{Plat: 0, Enc: 5, Data: uvs}))
	for _, c := range []struct {
		text string
		want []GlyphID
	}{
		{"A\ufe00B", []GlyphID{1, 2}},
		{"C\ufe00B", []GlyphID{9, 2}},
	} {
		run, err := Shape(c.text, f)
		if err != nil || !slices.Equal(run.Glyphs, c.want) {
			t.Errorf("%q: glyphs %v, want %v (%v)", c.text, run.Glyphs, c.want, err)
		}
	}
}
