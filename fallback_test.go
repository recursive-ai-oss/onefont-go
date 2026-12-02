package onefont

import (
	"slices"
	"testing"
)

// setFont covers exactly the listed code points.
type setFont map[rune]bool

func (s setFont) GlyphIndex(r rune) GlyphID {
	if s[r] {
		return 1
	}
	return 0
}

func cover(rs string) setFont {
	s := setFont{}
	for _, r := range rs {
		s[r] = true
	}
	return s
}

func TestFallbackRuns(t *testing.T) {
	latin, greek := cover("abc \n"), cover("\u03b1\u03b2 ")
	cases := []struct {
		name  string
		text  string
		fonts []GlyphMapper
		want  []FontRun
	}{
		{"empty", "", []GlyphMapper{latin}, nil},
		{"no fonts", "abc", nil, nil},
		{"split", "ab\u03b1\u03b2c", []GlyphMapper{latin, greek}, []FontRun{{0, 2, 0}, {2, 6, 1}, {6, 7, 0}}},
		{"shared space goes to first", "a \u03b1", []GlyphMapper{latin, greek}, []FontRun{{0, 2, 0}, {2, 4, 1}}},
		{"uncovered takes font 0", "a\u4e00\u03b1", []GlyphMapper{latin, greek}, []FontRun{{0, 4, 0}, {4, 6, 1}}},
		{"combining mark stays", "\u03b1\u0301a", []GlyphMapper{latin, greek}, []FontRun{{0, 4, 1}, {4, 5, 0}}},
		{"invisible follows previous", "\u03b1\u200b\u03b2a", []GlyphMapper{latin, greek}, []FontRun{{0, 7, 1}, {7, 8, 0}}},
		{"invisible at start is ordinary", "\u200b\u03b1", []GlyphMapper{latin, greek, greek}, []FontRun{{0, 3, 0}, {3, 5, 1}}},
		{"nil font", "a", []GlyphMapper{nil, latin}, []FontRun{{0, 1, 1}}},
	}
	for _, c := range cases {
		ch := NewFallbackChain(c.fonts...)
		got := ch.AppendRuns(nil, c.text)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestFallbackRunes(t *testing.T) {
	ch := NewFallbackChain(cover("a"), cover("\u03b1"))
	got := ch.AppendRunsRunes([]FontRun{{9, 9, 9}}, []rune("a\u03b1\u03b1"))
	want := []FontRun{{9, 9, 9}, {0, 1, 0}, {1, 3, 1}}
	if !slices.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
}

func FuzzFallback(f *testing.F) {
	f.Add("ab\u03b1\u200b\r\n\U0001F1E9\U0001F1EA\xff")
	ch := NewFallbackChain(cover("abc"), cover("\u03b1 "), nil, setFont{})
	f.Fuzz(func(t *testing.T, s string) {
		runs := ch.AppendRuns(nil, s)
		pos := 0
		for i, r := range runs {
			if r.Start != pos || r.End <= r.Start || r.Font < 0 || r.Font >= ch.Len() || (i > 0 && runs[i-1].Font == r.Font) {
				t.Fatalf("bad runs %v for %q", runs, s)
			}
			pos = r.End
		}
		if pos != len(s) {
			t.Fatalf("runs end at %d, text is %d bytes", pos, len(s))
		}
		var again []FontRun
		for r := range ch.Runs(s) {
			again = append(again, r)
		}
		if !slices.Equal(runs, again) {
			t.Fatal("Runs differs from AppendRuns")
		}
	})
}

func BenchmarkFallback(b *testing.B) {
	ch := NewFallbackChain(cover("abcdefghijklmnopqrstuvwxyz ."), cover("\u03b1\u03b2\u03b3"), cover("\u65e5\u672c"))
	text := "hello \u03b1\u03b2\u03b3 world \u65e5\u672c, fine. "
	var dst []FontRun
	b.SetBytes(int64(len(text)))
	b.ReportAllocs()
	for b.Loop() {
		dst = ch.AppendRuns(dst[:0], text)
	}
}
