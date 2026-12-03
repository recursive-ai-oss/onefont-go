package onefont

import (
	"reflect"
	"testing"
)

func TestParseFeatureRange(t *testing.T) {
	for _, c := range []struct {
		in         string
		tag        string
		val        uint32
		start, end int
		bad        bool
	}{
		{"liga", "liga", 1, 0, maxInt, false},
		{"-liga[3:5]", "liga", 0, 3, 5, false},
		{"smcp[:4]", "smcp", 1, 0, 4, false},
		{"salt=2[3:]", "salt", 2, 3, maxInt, false},
		{"kern[7]", "kern", 1, 7, 8, false},
		{"kern[7:", "", 0, 0, 0, true},
		{"kern[x:2]", "", 0, 0, 0, true},
		{"kern[]", "", 0, 0, 0, true},
		{"[1:2]", "", 0, 0, 0, true},
	} {
		r, err := ParseFeatureRange(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("%q: want error", c.in)
			}
			continue
		}
		if err != nil || r.Tag != MakeTag(c.tag) || r.Value != c.val || r.Start != c.start || r.End != c.end {
			t.Errorf("%q: got %+v, %v", c.in, r, err)
		}
	}
}

const maxInt = int(^uint(0) >> 1)

func TestFeatureRangesLigature(t *testing.T) {
	f := ligatureFont(t)
	off := func(start, end int) ShapeOption {
		return WithFeatureRanges(FeatureRange{Feature{MakeTag("liga"), 0}, start, end})
	}
	cases := []struct {
		name string
		opt  ShapeOption
		want []GlyphID
	}{
		{"no range", nil, []GlyphID{6, 6, 6}},
		{"middle off", off(2, 4), []GlyphID{6, 1, 2, 6}},
		{"first off", off(0, 2), []GlyphID{1, 2, 6, 6}},
		{"range outside the text", off(10, 20), []GlyphID{6, 6, 6}},
		{"empty range", off(4, 4), []GlyphID{6, 6, 6}},
		{"second letter off breaks its ligature", off(1, 2), []GlyphID{1, 2, 6, 6}},
		{"whole text", off(0, maxInt), []GlyphID{1, 2, 1, 2, 1, 2}},
	}
	for _, c := range cases {
		var opts []ShapeOption
		if c.opt != nil {
			opts = append(opts, c.opt)
		}
		r := shapeString(t, f, "ABABAB", opts...)
		if !reflect.DeepEqual(r.Glyphs, c.want) {
			t.Errorf("%s: glyphs %v, want %v", c.name, r.Glyphs, c.want)
		}
	}
}

func TestFeatureRangesRuns(t *testing.T) {
	f := ligatureFont(t)
	// Offsets count from the start of the whole text, not of each run.
	runs := []TextRun{{Start: 0, End: 4}, {Start: 4, End: 6}}
	var got [][]GlyphID
	for r, err := range NewShaper().ShapeRuns("ABABAB", f, runs,
		WithFeatureRanges(FeatureRange{Feature{MakeTag("liga"), 0}, 4, 6})) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, append([]GlyphID(nil), r.Run.Glyphs...))
	}
	if want := [][]GlyphID{{6, 6}, {1, 2}}; !reflect.DeepEqual(got, want) {
		t.Errorf("runs %v, want %v", got, want)
	}
}

// A feature switched off for the whole run can be switched on again for a
// range of it: the lookups must still be in the plan.
func TestFeatureRangesOnAfterRunWideOff(t *testing.T) {
	f := ligatureFont(t)
	off, err := ParseFeature("-liga")
	if err != nil {
		t.Fatal(err)
	}
	on := FeatureRange{Feature{MakeTag("liga"), 1}, 2, 4}
	r := shapeString(t, f, "ABABAB", WithFeatures(off), WithFeatureRanges(on))
	want := []GlyphID{1, 2, 6, 1, 2}
	if !reflect.DeepEqual(r.Glyphs, want) {
		t.Errorf("glyphs %v, want %v", r.Glyphs, want)
	}
}
