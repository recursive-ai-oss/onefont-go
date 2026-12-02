package shapeprep

import "testing"

// FuzzAnalysers checks that every analyser tiles any text, and that
// normalisation and joining give one output entry per mapped character.
func FuzzAnalysers(f *testing.F) {
	f.Add("\u0915\u094D\u0937 \u1000\u103A\u1039\u1001\u1031 \u1780\u17D2\u179A\u17B6 \u0F40\u0F72 \uA98F\uA9C0\u200C \u0628\u064E\u0627\u0E01\u0E48\u0E33")
	var ind IndicAnalyzer
	var khm KhmerAnalyzer
	var mym MyanmarAnalyzer
	var tib TibetanAnalyzer
	var use USEAnalyzer
	f.Fuzz(func(t *testing.T, s string) {
		text := []rune(s)
		_, _, a := ind.Analyze(text)
		_, _, b := khm.Analyze(text)
		_, _, c := mym.Analyze(text)
		_, _, d := tib.Analyze(text)
		_, e := use.Analyze(text)
		for i, x := range [][]Syllable{a, b, c, d, e} {
			if err := checkTiling(x, len(text)); err != "" {
				t.Fatalf("analyser %d: %s for %U", i, err, text)
			}
		}
		if got := JoiningForms(nil, text); len(got) != len(text) {
			t.Fatal("joining forms length")
		}
		n := Normalizer{Mode: NormCompose, Hebrew: true}
		out, idx := n.Normalize(nil, []int32{}, text)
		if len(out) != len(idx) {
			t.Fatalf("%d runes, %d indexes", len(out), len(idx))
		}
		for _, i := range idx {
			if i < 0 || int(i) >= len(text) {
				t.Fatalf("index %d out of range", i)
			}
		}
		out, idx = ThaiLaoPrepare(nil, []int32{}, text)
		if len(out) != len(idx) {
			t.Fatal("thai index length")
		}
	})
}

func BenchmarkAnalyse(b *testing.B) {
	deva := []rune("\u0915\u094D\u0937\u093F \u0930\u094D\u0915\u0902 \u0905\u0902 \u0916\u093E ")
	mymr := []rune("\u1015\u103C\u100A\u103A\u1011\u1031\u102C\u1004\u103A\u1005\u102F ")
	var ind IndicAnalyzer
	var mym MyanmarAnalyzer
	b.Run("indic", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			ind.Analyze(deva)
		}
	})
	b.Run("myanmar", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			mym.Analyze(mymr)
		}
	})
	b.Run("joining", func(b *testing.B) {
		text := []rune("\u0628\u0633\u0645 \u0627\u0644\u0644\u0647 \u0627\u0644\u0631\u062D\u0645\u0646")
		var dst []JoinForm
		b.ReportAllocs()
		for b.Loop() {
			dst = JoiningForms(dst[:0], text)
		}
	})
}
