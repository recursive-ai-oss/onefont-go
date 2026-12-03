package onefont

import (
	"reflect"
	"testing"
)

func TestWithGraphemeClusters(t *testing.T) {
	f := ligatureFont(t)
	cases := []struct {
		name, text    string
		defaultClusts []int
		graphemeClust []int
	}{
		// GB9b: a prepended character belongs to the cluster of the next one.
		{"prepend", "\u0600A", []int{0, 2}, []int{0, 0}},
		// GB9c: consonant, virama, consonant is one cluster; the half form
		// the font would draw for the first consonant is not a cluster of
		// its own.
		{"conjunct", "x\u0938\u094d\u0924\u0947y", nil, nil},
		{"plain", "AB", []int{0}, []int{0}},
	}
	for _, c := range cases {
		got := shapeString(t, f, c.text, WithGraphemeClusters())
		if c.name == "conjunct" {
			// The shaper may draw the conjunct with a different glyph count;
			// the cluster values of its glyphs must all be the conjunct's.
			for i, cl := range got.Clusters {
				if cl != 0 && cl != 1 && cl != 13 {
					t.Errorf("%s: glyph %d has cluster %d", c.name, i, cl)
				}
			}
			plain := shapeString(t, f, c.text)
			split := false
			for _, cl := range plain.Clusters {
				split = split || cl == 4 || cl == 7 || cl == 10
			}
			if !split {
				t.Errorf("%s: the default clusters %v do not split the conjunct", c.name, plain.Clusters)
			}
			continue
		}
		if !reflect.DeepEqual(got.Clusters, c.graphemeClust) {
			t.Errorf("%s with option: clusters %v, want %v", c.name, got.Clusters, c.graphemeClust)
		}
		plain := shapeString(t, f, c.text)
		if !reflect.DeepEqual(plain.Clusters, c.defaultClusts) {
			t.Errorf("%s default: clusters %v, want %v", c.name, plain.Clusters, c.defaultClusts)
		}
		if !reflect.DeepEqual(plain.Glyphs, got.Glyphs) || !reflect.DeepEqual(plain.AdvanceX, got.AdvanceX) {
			t.Errorf("%s: option changed glyphs or advances", c.name)
		}
	}
}
