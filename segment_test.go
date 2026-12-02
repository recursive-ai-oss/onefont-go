package onefont

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSegmentEmpty(t *testing.T) {
	var s Segmenter
	if got := s.AppendGraphemeBreaks(nil, ""); len(got) != 0 {
		t.Errorf("grapheme: %v", got)
	}
	if got := s.AppendWordBreaks(nil, ""); len(got) != 0 {
		t.Errorf("word: %v", got)
	}
	if got := s.AppendSentenceBreaks(nil, ""); len(got) != 0 {
		t.Errorf("sentence: %v", got)
	}
	if got := s.AppendLineBreaks(nil, ""); len(got) != 0 {
		t.Errorf("line: %v", got)
	}
}

func TestSegmentOffsets(t *testing.T) {
	var s Segmenter
	// 'é' is two bytes, the flag four per indicator, the invalid byte one rune.
	text := "é\U0001F1E9\U0001F1EA\xffa"
	got := s.AppendGraphemeBreaks([]int{-1}, text)
	want := []int{-1, 0, 2, 10, 11, 12}
	if !slices.Equal(got, want) {
		t.Errorf("byte offsets = %v, want %v", got, want)
	}
	got = s.AppendGraphemeBreaksRunes(nil, []rune(text))
	if want := []int{0, 1, 3, 4, 5}; !slices.Equal(got, want) {
		t.Errorf("rune indices = %v, want %v", got, want)
	}
}

func lb(pos int, mandatory bool) LineBreak { return LineBreak{Pos: pos, Mandatory: mandatory} }

func TestSegmentLineMandatory(t *testing.T) {
	var s Segmenter
	cases := []struct {
		text string
		want []LineBreak
	}{
		{"a b", []LineBreak{lb(2, false), lb(3, false)}},
		{"a\nb", []LineBreak{lb(2, true), lb(3, false)}},
		{"a\r\nb", []LineBreak{lb(3, true), lb(4, false)}},
		{"a\n", []LineBreak{lb(2, true)}},
		{"a\u2029b", []LineBreak{lb(4, true), lb(5, false)}},
		{"ab", []LineBreak{lb(2, false)}},
	}
	for _, c := range cases {
		if got := s.AppendLineBreaks(nil, c.text); !slices.Equal(got, c.want) {
			t.Errorf("%q: %v, want %v", c.text, got, c.want)
		}
	}
}

// Many terminators and long runs of attached characters stay linear.
func TestSegmentHostile(t *testing.T) {
	var s Segmenter
	big := []string{
		strings.Repeat(". ", 100000) + "a",
		"a." + strings.Repeat(" ", 200000) + "A",
		"a." + strings.Repeat("\"", 200000) + "b",
		strings.Repeat("\u0301", 200000),
		strings.Repeat("a\u200d", 100000),
		strings.Repeat("\U0001F1E9", 200001),
		strings.Repeat("1,", 100000),
		strings.Repeat("(", 100000) + "1" + strings.Repeat(")", 100000),
		strings.Repeat("\u0915\u094d", 100000) + "\u0915",
		strings.Repeat("\u202f ", 50000),
	}
	for i, text := range big {
		checkSegments(t, &s, text, i)
	}
}

// checkSegments verifies invariants of all four segmenters on text.
func checkSegments(t testing.TB, s *Segmenter, text string, id int) {
	t.Helper()
	valid := func(name string, bs []int, from0 bool) {
		prev := -1
		for _, b := range bs {
			if b <= prev || b < 0 || b > len(text) {
				t.Fatalf("%d: %s: breaks not increasing within the text: %v", id, name, bs[:min(len(bs), 20)])
			}
			if b < len(text) && !utf8.RuneStart(text[b]) && utf8.ValidString(text) {
				t.Fatalf("%d: %s: break %d inside a character", id, name, b)
			}
			prev = b
		}
		if len(text) == 0 {
			if len(bs) != 0 {
				t.Fatalf("%s: breaks for empty text", name)
			}
			return
		}
		if from0 && bs[0] != 0 {
			t.Fatalf("%d: %s: first break %d", id, name, bs[0])
		}
		if bs[len(bs)-1] != len(text) {
			t.Fatalf("%d: %s: last break %d, want %d", id, name, bs[len(bs)-1], len(text))
		}
	}
	valid("grapheme", s.AppendGraphemeBreaks(nil, text), true)
	valid("word", s.AppendWordBreaks(nil, text), true)
	valid("sentence", s.AppendSentenceBreaks(nil, text), true)
	var lb []int
	for _, b := range s.AppendLineBreaks(nil, text) {
		lb = append(lb, b.Pos)
	}
	valid("line", lb, false)
	if len(lb) > 0 && lb[0] == 0 {
		t.Fatalf("%d: line break at 0", id)
	}
}

func FuzzSegment(f *testing.F) {
	for _, s := range []string{"Hello, world. Bye!\n", "e\u0301 \U0001F468\u200d\U0001F469 \U0001F1E9\U0001F1EA", "1,234.5%", "\u0915\u094d\u0937", "a\xff\xfe b", "\"Q.\" a"} {
		f.Add(s)
	}
	var reused Segmenter
	f.Fuzz(func(t *testing.T, text string) {
		checkSegments(t, &reused, text, 0)
		var fresh Segmenter
		if !slices.Equal(reused.AppendWordBreaks(nil, text), fresh.AppendWordBreaks(nil, text)) ||
			!slices.Equal(reused.AppendLineBreaks(nil, text), fresh.AppendLineBreaks(nil, text)) {
			t.Fatal("reused Segmenter differs from fresh")
		}
	})
}
