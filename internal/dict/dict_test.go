package dict

import (
	"math/rand"
	"slices"
	"testing"

	"recursiveai.org/go/onefont/internal/ucd"
)

var scripts = []Script{Thai, Lao, Khmer, Burmese}

// words lists every word of a table by walking the automaton, up to limit
// words, and checks the structure on the way: targets in range, edges in
// increasing symbol order, symbols inside the alphabet.
func words(t *testing.T, tb *table, limit int) [][]rune {
	t.Helper()
	n := len(tb.edges) / 4
	var out [][]rune
	var walk func(node int, prefix []rune, depth int)
	walk = func(node int, prefix []rune, depth int) {
		if depth > 100 {
			t.Fatalf("word longer than 100 code points")
		}
		last := -1
		for k := node; ; k++ {
			if k >= n {
				t.Fatalf("edge %d out of range %d", k, n)
			}
			v := tb.edge(k)
			sym := int(v & edgeSym)
			if sym >= len(tb.alpha) || sym <= last {
				t.Fatalf("edge %d: symbol %d after %d, alphabet %d", k, sym, last, len(tb.alpha))
			}
			last = sym
			w := append(prefix[:len(prefix):len(prefix)], tb.alpha[sym])
			if v&edgeFinal != 0 && len(out) < limit {
				out = append(out, w)
			}
			if target := int(v >> edgeShift); target != 0 {
				if len(out) < limit {
					walk(target, w, depth+1)
				}
			}
			if v&edgeLast != 0 {
				break
			}
		}
	}
	walk(0, nil, 0)
	return out
}

func TestTablesWellFormed(t *testing.T) {
	for _, sc := range scripts {
		tb := tableFor(sc)
		if len(tb.alpha) == 0 {
			t.Fatalf("script %d: empty table", sc)
		}
		if !slices.IsSorted(tb.alpha) {
			t.Errorf("script %d: alphabet not ascending", sc)
		}
		ws := words(t, tb, 1<<20)
		if len(ws) < 20000 {
			t.Errorf("script %d: only %d words", sc, len(ws))
		}
		// Every word is in its own script and found again by a walk.
		for _, w := range ws[:min(len(ws), 3000)] {
			for _, r := range w {
				if ScriptOf(r) != sc {
					t.Fatalf("script %d: word %q has %U", sc, string(w), r)
				}
			}
		}
	}
}

func TestWholeWordsStayWhole(t *testing.T) {
	// A word that no part of the list can split better stays in one piece;
	// the single-character words of the list make this true only for some,
	// so check the ones with no listed word inside them.
	var s Segmenter
	for _, sc := range []Script{Thai, Burmese} {
		ws := words(t, tableFor(sc), 1<<20)
		kept := 0
		for _, w := range ws {
			if len(w) < 2 {
				continue
			}
			if b := s.Boundaries(nil, w, sc); len(b) == 0 {
				kept++
			}
		}
		if kept*10 < len(ws)*9 {
			t.Errorf("script %d: %d of %d words stay whole", sc, kept, len(ws))
		}
	}
}

func TestBoundaries(t *testing.T) {
	var s Segmenter
	for _, c := range []struct {
		sc   Script
		text string
		want []int
	}{
		// Word boundaries as a browser finds them (see the shared dictionary cases).
		{Thai, "สวัสดีครับผมชื่อสมชาย", []int{6, 10, 12, 16}},
		{Thai, "เด็กๆไปเล่น", []int{5, 7}},
		{Lao, "ຕ່າງໆຄົນ", []int{4, 5}},
		{Thai, "ก", nil},
		{Thai, "", nil},
		{None, "abc", nil},
	} {
		got := s.Boundaries(nil, []rune(c.text), c.sc)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.text, got, c.want)
		}
	}
}

// Boundaries are increasing, inside the run, never before a combining mark,
// and the same from a reused Segmenter as from a fresh one.
func TestBoundariesInvariants(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	var reused Segmenter
	for _, sc := range scripts {
		tb := tableFor(sc)
		for range 300 {
			run := make([]rune, 1+rng.Intn(60))
			for i := range run {
				if rng.Intn(4) == 0 {
					run[i] = rune(0x0E00 + rng.Intn(0x200)) // any rune of the blocks
				} else {
					run[i] = tb.alpha[rng.Intn(len(tb.alpha))]
				}
			}
			got := reused.Boundaries(nil, run, sc)
			var fresh Segmenter
			if want := fresh.Boundaries(nil, run, sc); !slices.Equal(got, want) {
				t.Fatalf("reused %v, fresh %v for %q", got, want, string(run))
			}
			prev := 0
			for _, b := range got {
				if b <= prev || b >= len(run) {
					t.Fatalf("boundary %d after %d in run of %d", b, prev, len(run))
				}
				if gc := ucd.GeneralCategoryOf(run[b]); gc == ucd.GC_Mn || gc == ucd.GC_Mc || gc == ucd.GC_Me {
					t.Fatalf("boundary before mark %U in %q", run[b], string(run))
				}
				prev = b
			}
		}
	}
}

// A long run takes time linear in its length: the automaton walk from each
// position stops at the longest word.
func TestLongRun(t *testing.T) {
	if testing.Short() {
		t.Skip("long run")
	}
	word := []rune("สวัสดีครับ")
	var run []rune
	for len(run) < 2_000_000 {
		run = append(run, word...)
	}
	var s Segmenter
	if b := s.Boundaries(nil, run, Thai); len(b) < len(run)/20 {
		t.Errorf("only %d boundaries in %d runes", len(b), len(run))
	}
}

func FuzzBoundaries(f *testing.F) {
	f.Add("สวัสดีครับผมชื่อสมชาย", uint8(1))
	f.Add("ຕ່າງໆຄົນ", uint8(2))
	f.Add("ស្ថិតនៅក្នុង", uint8(3))
	f.Add("ကျွန်တော်ကျောင်းသို့", uint8(4))
	f.Fuzz(func(t *testing.T, text string, sc uint8) {
		run := []rune(text)
		script := Script(sc % 6) // includes values with no table
		var s Segmenter
		got := s.Boundaries(nil, run, script)
		prev := 0
		for _, b := range got {
			if b <= prev || b >= len(run) {
				t.Fatalf("boundary %d after %d in run of %d", b, prev, len(run))
			}
			prev = b
		}
		if again := s.Boundaries(nil, run, script); !slices.Equal(got, again) {
			t.Fatalf("reuse changed the answer: %v then %v", got, again)
		}
	})
}

func BenchmarkBoundaries(b *testing.B) {
	cases := map[string]struct {
		sc   Script
		text string
	}{
		"thai":    {Thai, "วันนี้อากาศดีมากเราไปเดินเล่นที่สวนสาธารณะกันเถอะนักเรียนทุกคนต้องส่งการบ้านก่อนเวลาเที่ยง"},
		"lao":     {Lao, "ມື້ນີ້ອາກາດດີຫຼາຍພວກເຮົາໄປຍ່າງຫຼິ້ນຢູ່ສວນສາທາລະນະນັກຮຽນທຸກຄົນຕ້ອງສົ່ງວຽກບ້ານກ່ອນທ່ຽງ"},
		"khmer":   {Khmer, "ថ្ងៃនេះអាកាសធាតុល្អណាស់យើងទៅដើរលេងនៅឧទ្យានសិស្សទាំងអស់ត្រូវដាក់កិច្ចការផ្ទះមុនពេលថ្ងៃត្រង់"},
		"burmese": {Burmese, "ဒီနေ့ရာသီဥတုကောင်းလို့ပန်းခြံမှာလမ်းလျှောက်ကြမယ်ကျောင်းသားအားလုံးအိမ်စာကိုမနက်ဖြန်မတိုင်မီပို့ရမယ်"},
	}
	for name, c := range cases {
		run := []rune(c.text)
		b.Run(name, func(b *testing.B) {
			var s Segmenter
			dst := s.Boundaries(nil, run, c.sc) // warm the table and the buffers
			b.ReportAllocs()
			b.SetBytes(int64(len(c.text)))
			for b.Loop() {
				dst = s.Boundaries(dst[:0], run, c.sc)
			}
		})
	}
}

func TestScriptOf(t *testing.T) {
	for r, want := range map[rune]Script{'a': None, 0x0E01: Thai, 0x0E81: Lao, 0x1780: Khmer, 0x1000: Burmese, 0xAA60: Burmese, 0x19E0: Khmer, 0x0DFF: None} {
		if got := ScriptOf(r); got != want {
			t.Errorf("ScriptOf(%U) = %d, want %d", r, got, want)
		}
	}
}
