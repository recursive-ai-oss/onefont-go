package onefont

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLineBreaksDictionaryThai(t *testing.T) {
	const text = "สวัสดีครับผมชื่อสมชาย"
	var s Segmenter
	got := s.AppendLineBreaks(nil, text)
	// Words: สวัสดี ครับ ผม ชื่อ สมชาย.
	var want []LineBreak
	for _, r := range []int{6, 10, 12, 16, 21} {
		want = append(want, LineBreak{Pos: len([]byte(string([]rune(text)[:r])))})
	}
	if !slices.Equal(got, want) {
		t.Errorf("default: got %v, want %v", got, want)
	}

	s.NoDictionary = true
	got = s.AppendLineBreaks(nil, text)
	if want := []LineBreak{{Pos: len(text)}}; !slices.Equal(got, want) {
		t.Errorf("NoDictionary: got %v, want %v", got, want)
	}
}

func TestLineBreaksDictionaryKeepsOtherBreaks(t *testing.T) {
	// A space, a hard break and Latin text around a Thai run: the rules'
	// breaks stay as they are, with the mandatory flag, and the run adds its own.
	text := "ab สวัสดีครับ\ncd"
	var s Segmenter
	var plain, withDict []LineBreak
	s.NoDictionary = true
	plain = s.AppendLineBreaks(nil, text)
	s.NoDictionary = false
	withDict = s.AppendLineBreaks(nil, text)

	for _, b := range plain {
		if !slices.Contains(withDict, b) {
			t.Errorf("break %v of the rules is missing with the dictionary: %v", b, withDict)
		}
	}
	if len(withDict) != len(plain)+1 {
		t.Errorf("want one added break, got %v against %v", withDict, plain)
	}
	// The added break is between สวัสดี and ครับ.
	added := len("ab สวัสดี")
	if !slices.Contains(withDict, LineBreak{Pos: added}) {
		t.Errorf("no break at %d in %v", added, withDict)
	}
	for i := 1; i < len(withDict); i++ {
		if withDict[i].Pos <= withDict[i-1].Pos {
			t.Fatalf("breaks not increasing: %v", withDict)
		}
	}
}

func TestLineBreaksDictionaryScripts(t *testing.T) {
	// Each script splits somewhere and stays on character boundaries.
	for name, text := range map[string]string{
		"lao":     "ມື້ນີ້ອາກາດດີຫຼາຍ",
		"khmer":   "ថ្ងៃនេះអាកាសធាតុល្អណាស់",
		"burmese": "ဒီနေ့ရာသီဥတုကောင်းလို့",
	} {
		var s Segmenter
		got := s.AppendLineBreaks(nil, text)
		if len(got) < 2 {
			t.Errorf("%s: no break inside %q: %v", name, text, got)
		}
		for _, b := range got {
			if b.Pos < len(text) && !utf8.RuneStart(text[b.Pos]) {
				t.Errorf("%s: bad offset %d", name, b.Pos)
			}
		}
	}
}

func TestLineBreaksDictionaryHostile(t *testing.T) {
	// Invalid bytes inside a run, a lone mark, a run of one: no panic and
	// increasing offsets ending at the end of the text.
	for _, text := range []string{
		"ส\xffวัสดี\xc0ครับ",
		"\u0e31",
		"ก",
		"\u0e40",
		"ๆๆๆๆ",
		"ໆໆໆ",
		"สวัสดี\u0e46ครับ",
		"ກ\u200dຂ",
		strings.Repeat("ក្", 5000),
	} {
		var s Segmenter
		got := s.AppendLineBreaks(nil, text)
		if len(got) == 0 || got[len(got)-1].Pos != len(text) {
			t.Errorf("%q: %v", text, got)
		}
		for i := 1; i < len(got); i++ {
			if got[i].Pos <= got[i-1].Pos {
				t.Errorf("%q: not increasing: %v", text, got)
			}
		}
	}
}

func TestLineBreaksDictionaryReuse(t *testing.T) {
	texts := []string{"สวัสดีครับ", "abc def", "ມື້ນີ້ອາກາດດີ", "ថ្ងៃនេះ", "สวัสดี"}
	var reused Segmenter
	for range 3 {
		for _, text := range texts {
			var fresh Segmenter
			if a, b := reused.AppendLineBreaks(nil, text), fresh.AppendLineBreaks(nil, text); !slices.Equal(a, b) {
				t.Errorf("%q: reused %v, fresh %v", text, a, b)
			}
		}
	}
}

func Example_dictionaryLineBreaks() {
	text := "สวัสดีครับ"
	var s Segmenter
	prev := 0
	for _, b := range s.AppendLineBreaks(nil, text) {
		fmt.Println(text[prev:b.Pos])
		prev = b.Pos
	}
	// With the dictionary off, UAX #14 alone treats the run as one word.
	s.NoDictionary = true
	fmt.Println(len(s.AppendLineBreaks(nil, text)))
	// Output:
	// สวัสดี
	// ครับ
	// 1
}

func FuzzLineBreaksDictionary(f *testing.F) {
	f.Add("สวัสดีครับ ผมชื่อ\nสมชาย")
	f.Add("ມື້ນີ້ອາກາດດີ ໆ ຫຼາຍ")
	f.Add("ថ្ងៃនេះ\u200bអាកាស")
	f.Add("ဒီနေ့ရာသီဥတု abc")
	f.Add("ก\xff\u0e31ๆเ")
	f.Fuzz(func(t *testing.T, text string) {
		var s Segmenter
		with := s.AppendLineBreaks(nil, text)
		s.NoDictionary = true
		without := s.AppendLineBreaks(nil, text)
		if len(text) == 0 {
			return
		}
		if len(with) == 0 || with[len(with)-1].Pos != len(text) {
			t.Fatalf("no break at the end: %v", with)
		}
		for i := 1; i < len(with); i++ {
			if with[i].Pos <= with[i-1].Pos {
				t.Fatalf("not increasing: %v", with)
			}
		}
		// The dictionary only adds breaks.
		for _, b := range without {
			if !slices.Contains(with, b) {
				t.Fatalf("break %v of the rules lost: %v", b, with)
			}
		}
	})
}

func BenchmarkLineBreaksThai(b *testing.B) {
	text := strings.Repeat("วันนี้อากาศดีมากเราไปเดินเล่นที่สวนสาธารณะกันเถอะ นักเรียนทุกคนต้องส่งการบ้านก่อนเวลาเที่ยง ", 20)
	for _, dict := range []bool{false, true} {
		b.Run(fmt.Sprintf("dictionary=%v", dict), func(b *testing.B) {
			var s Segmenter
			s.NoDictionary = !dict
			dst := s.AppendLineBreaks(nil, text)
			b.ReportAllocs()
			b.SetBytes(int64(len(text)))
			for b.Loop() {
				dst = s.AppendLineBreaks(dst[:0], text)
			}
		})
	}
}
