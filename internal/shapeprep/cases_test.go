package shapeprep

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/ucd"
)

// The shaping cases of the shared test data carry the cluster values
// HarfBuzz gave for real fonts. Syllable boundaries must show up in them:
// a glyph stream has a cluster boundary at every syllable start, except
// where the syllable begins with a combining mark (which joins the cluster
// before it) or its glyphs were deleted. For the scripts whose shapers do
// not split clusters inside a syllable, every cluster value must also be a
// syllable start.

type dataCase struct {
	Operation struct {
		Args struct {
			Script string `json:"script"`
		} `json:"args"`
	} `json:"operation"`
	Expect struct {
		Glyphs []struct {
			Cluster int `json:"cluster"`
		} `json:"glyphs"`
	} `json:"expect"`
}

type analyser func(text []rune) []Syllable

func analysers() map[string]analyser {
	var ind IndicAnalyzer
	var khm KhmerAnalyzer
	var mym MyanmarAnalyzer
	var tib TibetanAnalyzer
	var use USEAnalyzer
	indic := func(t []rune) []Syllable { _, _, s := ind.Analyze(t); return s }
	m := map[string]analyser{
		"Khmr": func(t []rune) []Syllable { _, _, s := khm.Analyze(t); return s },
		"Mymr": func(t []rune) []Syllable { _, _, s := mym.Analyze(t); return s },
		"Tibt": func(t []rune) []Syllable { _, _, s := tib.Analyze(t); return s },
		"Java": func(t []rune) []Syllable { _, s := use.Analyze(t); return s },
		"Bali": func(t []rune) []Syllable { _, s := use.Analyze(t); return s },
	}
	for _, s := range []string{"Deva", "Beng", "Gujr", "Guru", "Knda", "Mlym", "Orya", "Taml", "Telu", "Sinh"} {
		m[s] = indic
	}
	return m
}

// isContinuation reports whether a character joins the cluster before it in
// HarfBuzz's output: marks and ZWJ.
func isContinuation(r rune) bool {
	switch ucd.GeneralCategoryOf(r) {
	case ucd.GC_Mn, ucd.GC_Mc, ucd.GC_Me:
		return true
	}
	return r == 0x200D
}

func TestSharedClusters(t *testing.T) {
	dir := os.Getenv("ONEFONT_TEST_DATA")
	if dir == "" {
		t.Skip("ONEFONT_TEST_DATA is not set")
	}
	merging := map[string]bool{"Khmr": true, "Mymr": true, "Java": true, "Bali": true, "Tibt": true}
	an := analysers()
	files, _ := filepath.Glob(filepath.Join(dir, "suites/shape/*/*/case.json"))
	sort.Strings(files)
	cases, bad := 0, 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var c dataCase
		if json.Unmarshal(data, &c) != nil {
			continue
		}
		a := an[c.Operation.Args.Script]
		if a == nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(filepath.Dir(f), "text.txt"))
		if err != nil {
			continue
		}
		text := []rune(string(raw))
		cases++
		sylls := a(text)
		starts := map[int]bool{}
		for _, s := range sylls {
			starts[s.Start] = true
		}
		want := map[int]bool{}
		for _, g := range c.Expect.Glyphs {
			want[g.Cluster] = true
		}
		var problems []string
		for s := range starts {
			if !want[s] && !isContinuation(text[s]) {
				problems = append(problems, "syllable start "+itoa(s)+" is no cluster")
			}
		}
		// A cluster value inside a syllable is normal: a joiner keeps its own
		// value, and the Indic shapers leave the consonants of a conjunct
		// apart. For the other scripts, and for a letter that follows no
		// virama, joiner or nukta, a cluster that is no syllable start means
		// a missed boundary.
		for w := range want {
			if starts[w] || w == 0 || w >= len(text) || text[w] == 0x200C || text[w] == 0x200D {
				continue
			}
			prevJoins := text[w-1] == 0x200C || text[w-1] == 0x200D
			switch ucd.IndicSyllabicCategoryOf(text[w-1]) {
			case ucd.InSC_Virama, ucd.InSC_Invisible_Stacker, ucd.InSC_Nukta, ucd.InSC_Consonant_Preceding_Repha:
				prevJoins = true
			}
			if merging[c.Operation.Args.Script] || (!prevJoins && !isContinuation(text[w])) {
				problems = append(problems, "cluster "+itoa(w)+" is no syllable start")
			}
		}
		if len(problems) > 0 {
			bad++
			sort.Strings(problems)
			t.Errorf("%s/%s: %s: %s (syllables %v)", c.Operation.Args.Script, filepath.Base(filepath.Dir(f)), runesHex(text), strings.Join(problems, "; "), sylls)
		}
	}
	t.Logf("%d cases checked, %d disagree", cases, bad)
}

func itoa(n int) string { return strconv.Itoa(n) }

func runesHex(rs []rune) string {
	var sb strings.Builder
	for i, r := range rs {
		if i > 0 {
			sb.WriteByte(' ')
		}
		const hex = "0123456789ABCDEF"
		sb.WriteString("U+")
		started := false
		for sh := 20; sh >= 0; sh -= 4 {
			d := byte(r >> uint(sh) & 15)
			if d != 0 || started || sh <= 12 {
				sb.WriteByte(hex[d])
				started = true
			}
		}
	}
	return sb.String()
}
