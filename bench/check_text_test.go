package bench

import (
	"slices"
	"testing"

	"github.com/rivo/uniseg"
	"golang.org/x/text/unicode/bidi"
	"recursiveai.org/go/onefont"
)

// TestSegmentAgrees compares boundary lists. A difference is reported, not
// failed on, where uniseg implements an older Unicode version than onefont
// (17.0.0); the benchmark inputs are chosen so none is expected.
func TestSegmentAgrees(t *testing.T) {
	var s onefont.Segmenter
	for _, row := range textRows {
		cut := func(first func(string, int) (int, string, int)) []int {
			var o []int
			pos, rest, state := 0, row.text, -1
			for len(rest) > 0 {
				var n int
				n, rest, state = first(rest, state)
				pos += n
				o = append(o, pos)
			}
			return o
		}
		g := cut(func(t string, st int) (int, string, int) {
			c, r, _, ns := uniseg.FirstGraphemeClusterInString(t, st)
			return len(c), r, ns
		})
		l := cut(func(t string, st int) (int, string, int) {
			c, r, _, ns := uniseg.FirstLineSegmentInString(t, st)
			return len(c), r, ns
		})
		w := cut(func(t string, st int) (int, string, int) {
			c, r, ns := uniseg.FirstWordInString(t, st)
			return len(c), r, ns
		})
		se := cut(func(t string, st int) (int, string, int) {
			c, r, ns := uniseg.FirstSentenceInString(t, st)
			return len(c), r, ns
		})
		var lb []int
		for _, b := range s.AppendLineBreaks(nil, row.text) {
			lb = append(lb, b.Pos)
		}
		for _, c := range []struct {
			name      string
			got, want []int
		}{
			{"grapheme", s.AppendGraphemeBreaks(nil, row.text), g},
			{"line", lb, l},
			{"word", s.AppendWordBreaks(nil, row.text), w},
			{"sentence", s.AppendSentenceBreaks(nil, row.text), se},
		} {
			if !slices.Equal(c.got, c.want) {
				t.Errorf("%s/%s: onefont %d boundaries, uniseg %d", c.name, row.name, len(c.got), len(c.want))
			} else {
				t.Logf("%s/%s: %d boundaries, equal", c.name, row.name, len(c.got))
			}
		}
	}
}

// TestBidiAgrees compares the directions of the runs in visual order.
func TestBidiAgrees(t *testing.T) {
	for _, row := range textRows[:3] {
		var bd onefont.Bidi
		bd.Resolve(row.text, onefont.DirectionAuto)
		var got []bool
		for _, p := range bd.Paragraphs() {
			for r := range bd.Runs(p.Start, p.End) {
				got = append(got, r.RTL())
			}
		}
		var p bidi.Paragraph
		if _, err := p.SetString(row.text); err != nil {
			t.Fatal(err)
		}
		o, err := p.Order()
		if err != nil {
			t.Fatal(err)
		}
		var want []bool
		for i := range o.NumRuns() {
			r := o.Run(i)
			want = append(want, r.Direction() == bidi.RightToLeft)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: onefont %d runs, x/text %d", row.name, len(got), len(want))
		} else {
			t.Logf("%s: %d runs, directions equal", row.name, len(got))
		}
	}
}
