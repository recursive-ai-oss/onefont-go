package onefont

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// The plain-run path must give exactly what the general path gives: every
// field of the Run, for every font, text and option set. These tests shape
// each input twice, once as usual and once with the fast path switched off,
// and compare the whole Runs.

// diffRuns describes the first difference between two runs, or "".
func diffRuns(a, b *Run) string {
	if a.Direction != b.Direction || a.Script != b.Script {
		return fmt.Sprintf("direction/script %v %q vs %v %q", a.Direction, a.Script, b.Direction, b.Script)
	}
	if !slices.Equal(a.Glyphs, b.Glyphs) {
		return fmt.Sprintf("glyphs\n fast %v\n full %v", a.Glyphs, b.Glyphs)
	}
	if !slices.Equal(a.Clusters, b.Clusters) {
		return fmt.Sprintf("clusters\n fast %v\n full %v", a.Clusters, b.Clusters)
	}
	if !slices.Equal(a.AdvanceX, b.AdvanceX) {
		return fmt.Sprintf("advance x\n fast %v\n full %v", a.AdvanceX, b.AdvanceX)
	}
	if !slices.Equal(a.AdvanceY, b.AdvanceY) {
		return fmt.Sprintf("advance y\n fast %v\n full %v", a.AdvanceY, b.AdvanceY)
	}
	if !slices.Equal(a.OffsetX, b.OffsetX) {
		return fmt.Sprintf("offset x\n fast %v\n full %v", a.OffsetX, b.OffsetX)
	}
	if !slices.Equal(a.OffsetY, b.OffsetY) {
		return fmt.Sprintf("offset y\n fast %v\n full %v", a.OffsetY, b.OffsetY)
	}
	if !slices.Equal(a.Origins, b.Origins) {
		return fmt.Sprintf("origins\n fast %v\n full %v", a.Origins, b.Origins)
	}
	return ""
}

// fastPair shapes with a Shaper that may take the fast path and one that
// never does, both reused across calls like a layout engine's.
type fastPair struct {
	fast, full *Shaper
	rf, rg     Run
	hits       int // runs the fast path shaped
	runs       int
}

func newFastPair() *fastPair {
	p := &fastPair{fast: NewShaper(), full: NewShaper()}
	p.full.noFast = true
	return p
}

// check shapes text both ways and returns a description of any difference.
func (p *fastPair) check(text string, font Font, opts ...ShapeOption) string {
	before := p.fast.fastHits
	errF := p.fast.Shape(&p.rf, text, font, opts...)
	errG := p.full.Shape(&p.rg, text, font, opts...)
	p.runs++
	p.hits += p.fast.fastHits - before
	if (errF == nil) != (errG == nil) || errF != nil && errF.Error() != errG.Error() {
		return fmt.Sprintf("error %v vs %v", errF, errG)
	}
	if errF != nil {
		return ""
	}
	return diffRuns(&p.rf, &p.rg)
}

// fastTestFaces returns Liberation Sans, the synthetic faces and, when the
// the shared test data is available, every font of it.
func fastTestFaces(t testing.TB) map[string]*Face {
	faces := map[string]*Face{"liberation": liberationFace(t)}
	for name, data := range map[string][]byte{"synthetic-ttf": fonttest.TrueType(), "synthetic-cff": fonttest.CFF()} {
		faces[name] = mustParse(t, data)
	}
	for _, f := range []string{"NotoSans-Shaping-Subset.ttf", "NotoSans-Bidi-Subset.ttf", "NotoSansCJK-Subset.otf"} {
		if data, err := os.ReadFile(filepath.Join("bench/testdata", f)); err == nil {
			if face, err := Parse(data); err == nil {
				faces[f] = face
			}
		}
	}
	if root := os.Getenv("ONEFONT_TEST_DATA"); root != "" {
		files, _ := filepath.Glob(filepath.Join(root, "fonts", "*"))
		for _, f := range files {
			switch filepath.Ext(f) {
			case ".ttf", ".otf":
			default:
				continue
			}
			if data, err := os.ReadFile(f); err == nil {
				if face, err := Parse(data); err == nil {
					faces["data/"+filepath.Base(f)] = face
				}
			}
		}
	}
	return faces
}

var fastOptionSets = map[string][]ShapeOption{
	"default": nil,
	"ltr":     {WithDirection(DirectionLTR)},
	"rtl":     {WithDirection(DirectionRTL)},
	"lang":    {WithDirection(DirectionLTR), WithLanguage("en")},
	"turkish": {WithDirection(DirectionLTR), WithLanguage("tr")},
	"nokern":  {WithDirection(DirectionLTR), WithFeatures(Feature{MakeTag("kern"), 0})},
	"noliga":  {WithDirection(DirectionLTR), WithFeatures(Feature{MakeTag("liga"), 0}, Feature{MakeTag("clig"), 0}, Feature{MakeTag("calt"), 0})},
	"sups":    {WithDirection(DirectionLTR), WithFeatures(Feature{MakeTag("sups"), 1})},
	"subs":    {WithDirection(DirectionLTR), WithFeatures(Feature{MakeTag("subs"), 1})},
	"smcp":    {WithDirection(DirectionLTR), WithFeatures(Feature{MakeTag("smcp"), 1}, Feature{MakeTag("onum"), 1})},
	"salt":    {WithDirection(DirectionLTR), WithFeatures(Feature{MakeTag("salt"), 2}, Feature{MakeTag("ss01"), 1}, Feature{MakeTag("dlig"), 1})},
	"latn":    {WithScript("Latn"), WithDirection(DirectionLTR)},
	"cyrl":    {WithScript("Cyrl"), WithLanguage("ru")},
	"carried": {WithDefaultScript("Latn")},
	"origins": {WithOrigins()},
	"unknown": {WithScript("Qqqq")},
}

// fastCorpus is Latin text the fast path should take: the prose in pieces,
// plus short cells, ligature triggers, digits, punctuation and a little text
// it must refuse.
func fastCorpus(t testing.TB) []string {
	prose := proseText(t)
	var texts []string
	paras := strings.Split(strings.TrimSpace(prose), "\n")
	texts = append(texts, paras...)
	texts = append(texts, prose, proseASCII(t))
	for _, p := range paras[:20] {
		texts = append(texts, strings.Fields(p)...)
	}
	texts = append(texts,
		"Invoice 2024-0117", "Quantity", "Net revenue (EUR)", "1,234,567.89", "12.5%", "A", " ", "  ", "a b",
		"fi fl ffi ffl ff fj ft Th", "office affluent waffle efficient", "AVATAR To Wa Yo P. LT", "T.A.V. y. r, f.",
		"x² H₂O 1/2 ½ ¼ № ™ © ® € £ ¥", "naïve café Zürich Ångström Łódź Šibenik", "Ǆ ǅ ǆ Ǉ ǈ ǉ ĳ ĲÀ", "\u00a0nbsp\u00a0 \u2002en\u2003em\u2009thin",
		"“quoted” ‘single’ – — … • ·", "αβγ ΑΒΓ Привет мир", "日本語のテキスト 漢字", "mixed Привет text", "tab\there", "line\nbreak", "soft\u00adhyphen",
		"e\u0301 combining", "a\u200db", "a\u200cb", "emoji 😀 text", "\xff\xfe invalid", "x\ufe0fy", "العربية", "שלום", "abc שלום", "12\u066034", "\u0640\u0640",
		"i\u0307 j\u0301 ï", "fi\u0301", "f\u0301i",
	)
	return texts
}

func TestFastPathEqualsFull(t *testing.T) {
	faces := fastTestFaces(t)
	names := make([]string, 0, len(faces))
	for n := range faces {
		names = append(names, n)
	}
	sort.Strings(names)
	texts := fastCorpus(t)
	rng := rand.New(rand.NewSource(1))
	pool := []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 .,;:!?-'\"()/%&@#$ fi fl ffi ff AVTWY éèàüöñçßÅøæ“”‘’–—…€£ αβγ ЖДЛ 日本 \u0301\u0308 \u00a0\u200d")
	for i := 0; i < 300; i++ {
		var sb strings.Builder
		for n := 1 + rng.Intn(60); n > 0; n-- {
			sb.WriteRune(pool[rng.Intn(len(pool))])
		}
		texts = append(texts, sb.String())
	}
	if testing.Short() {
		texts = texts[:len(texts)/2]
	}
	optNames := make([]string, 0, len(fastOptionSets))
	for n := range fastOptionSets {
		optNames = append(optNames, n)
	}
	sort.Strings(optNames)
	for _, fn := range names {
		face := faces[fn]
		hits, runs := 0, 0
		for _, on := range optNames {
			p := newFastPair()
			for _, text := range texts {
				if d := p.check(text, face, fastOptionSets[on]...); d != "" {
					t.Fatalf("%s %s %q: %s", fn, on, text, d)
				}
			}
			hits += p.hits
			runs += p.runs
		}
		t.Logf("%s: %d runs, %d on the fast path", fn, runs, hits)
		if fn == "liberation" && hits < runs/3 {
			t.Errorf("%s: only %d of %d runs took the fast path", fn, hits, runs)
		}
	}
}

// One Shaper alternates between faces and option sets, as a layout engine
// with several fonts does.
func TestFastPathInterleaved(t *testing.T) {
	faces := fastTestFaces(t)
	var list []*Face
	for _, n := range []string{"liberation", "synthetic-ttf", "NotoSans-Shaping-Subset.ttf", "synthetic-cff", "NotoSansCJK-Subset.otf"} {
		if f := faces[n]; f != nil {
			list = append(list, f)
		}
	}
	texts := fastCorpus(t)
	p := newFastPair()
	rng := rand.New(rand.NewSource(2))
	var opts [][]ShapeOption
	for _, o := range fastOptionSets {
		opts = append(opts, o)
	}
	sort.Slice(opts, func(i, j int) bool { return len(opts[i]) < len(opts[j]) })
	for i := 0; i < 4000; i++ {
		f := list[rng.Intn(len(list))]
		text := texts[rng.Intn(len(texts))]
		if len(text) > 400 && rng.Intn(4) != 0 {
			text = text[:rng.Intn(400)]
		}
		if d := p.check(text, f, opts[rng.Intn(len(opts))]...); d != "" {
			t.Fatalf("%q: %s", text, d)
		}
	}
	if p.hits == 0 {
		t.Error("the fast path never ran")
	}
}

// Shaping into a reused Run after a longer or shorter text leaves nothing of
// the earlier text behind.
func TestFastPathReusesRun(t *testing.T) {
	f := liberationFace(t)
	s := NewShaper()
	var run, fresh Run
	for _, text := range []string{"a long text with many glyphs in it, ffi fl", "x", "", "fi", "ab", "Hello, World"} {
		if err := s.Shape(&run, text, f); err != nil {
			t.Fatal(err)
		}
		if err := NewShaper().Shape(&fresh, text, f); err != nil {
			t.Fatal(err)
		}
		if d := diffRuns(&run, &fresh); d != "" {
			t.Fatalf("%q: %s", text, d)
		}
	}
	if s.fastHits == 0 {
		t.Error("the fast path never ran")
	}
}

func TestFastPathEqualsFullShared(t *testing.T) {
	root := os.Getenv("ONEFONT_TEST_DATA")
	if root == "" {
		t.Skip("ONEFONT_TEST_DATA not set")
	}
	groups, _ := filepath.Glob(filepath.Join(root, "suites", "shape", "*"))
	faces := map[string]*Face{}
	p := newFastPair()
	cases := 0
	for _, gdir := range groups {
		cs, _ := filepath.Glob(filepath.Join(gdir, "*", "case.json"))
		sort.Strings(cs)
		for _, cj := range cs {
			data, err := os.ReadFile(cj)
			if err != nil {
				t.Fatal(err)
			}
			var c dataShapeCase
			if err := json.Unmarshal(data, &c); err != nil || len(c.Operation.Fonts) == 0 {
				continue
			}
			rs, err := c.runes(filepath.Dir(cj))
			if err != nil {
				continue
			}
			fo := c.Operation.Fonts[0]
			key := fmt.Sprintf("%s#%d", fo.Path, fo.Face)
			face := faces[key]
			if face == nil {
				fd, err := os.ReadFile(filepath.Join(root, "fonts", fo.Path))
				if err != nil {
					continue
				}
				if face, err = Parse(fd, WithFace(fo.Face)); err != nil {
					continue
				}
				faces[key] = face
			}
			var font Font = face
			if len(c.Operation.Args.Variations) > 0 {
				var vs []Variation
				for tag, v := range c.Operation.Args.Variations {
					vs = append(vs, Variation{Tag: MakeTag(tag), Value: float32(v)})
				}
				inst, err := face.Instance(vs...)
				if err != nil {
					continue
				}
				font = inst
			}
			var opts []ShapeOption
			if c.Operation.Args.Script != "" {
				opts = append(opts, WithScript(c.Operation.Args.Script))
			}
			if c.Operation.Args.Direction == "rtl" {
				opts = append(opts, WithDirection(DirectionRTL))
			} else {
				opts = append(opts, WithDirection(DirectionLTR))
			}
			if c.Operation.Args.Language != nil {
				opts = append(opts, WithLanguage(*c.Operation.Args.Language))
			}
			if c.Operation.Args.ClusterLevel == "grapheme" {
				opts = append(opts, WithGraphemeClusters())
			}
			for _, fs := range c.Operation.Args.Features {
				fr, err := ParseFeatureRange(fs)
				if err != nil {
					continue
				}
				if fr.End == 1<<63-1 && fr.Start == 0 {
					opts = append(opts, WithFeatures(fr.Feature))
				} else {
					opts = append(opts, WithFeatureRanges(fr))
				}
			}
			cases++
			if d := p.check(string(rs), font, opts...); d != "" {
				t.Fatalf("%s: %s", cj, d)
			}
			// The same text again without an explicit script, which lets the
			// text pick it and so reaches the fast path for Latin cases.
			if c.Operation.Args.Script != "" {
				if d := p.check(string(rs), font, opts[1:]...); d != "" {
					t.Fatalf("%s (no script): %s", cj, d)
				}
			}
		}
	}
	t.Logf("%d shared cases, %d runs, %d on the fast path", cases, p.runs, p.hits)
}

// The synthetic font with a ligature and a kern pair shapes on the fast path
// the way the general path shapes it.
func TestFastPathSyntheticLayout(t *testing.T) {
	f := ligatureFont(t)
	p := newFastPair()
	for _, text := range []string{"AB", "ABAB", "ABABA", "BABA", "AAB", "BBA", "A", "B", "ABxAB", "A B", "ABAB\u0301"} {
		for _, opts := range fastOptionSets {
			if d := p.check(text, f, opts...); d != "" {
				t.Fatalf("%q: %s", text, d)
			}
		}
	}
	if p.hits == 0 {
		t.Fatal("the fast path never ran")
	}
	// The ligature and the kern are really applied, not skipped.
	var r Run
	if err := p.fast.Shape(&r, "ABAB", f, WithDirection(DirectionLTR)); err != nil {
		t.Fatal(err)
	}
	var plain Run
	if err := p.fast.Shape(&plain, "ABAB", f, WithDirection(DirectionLTR), WithFeatures(Feature{MakeTag("liga"), 0}, Feature{MakeTag("kern"), 0})); err != nil {
		t.Fatal(err)
	}
	if r.Len() >= plain.Len() {
		t.Errorf("no ligature: %d glyphs against %d without features", r.Len(), plain.Len())
	}
}

// FuzzShapeFast compares the fast path with the general path on arbitrary
// font bytes and text, through Shapers that are reused between inputs.
func FuzzShapeFast(f *testing.F) {
	lf := ligatureFont(f)
	f.Add(lf.data, "ABABA fi AB", byte(0))
	f.Add(lf.data, "ABAB", byte(5))
	f.Add(fonttest.TrueType(), "ABAB \u0301\u200d", byte(0))
	f.Add(fonttest.CFF(), "AB AB", byte(2))
	if data, err := os.ReadFile("testdata/webfont/NotoSans-Subset-Regular.ttf"); err == nil {
		f.Add(data, "Efficient office AVATAR fi 12.5% naïve", byte(1))
		f.Add(data, "Efficient office AVATAR fi 12.5% naïve", byte(0x31))
	}
	p := newFastPair()
	f.Fuzz(func(t *testing.T, font []byte, text string, flags byte) {
		face, err := Parse(font)
		if err != nil {
			return
		}
		var opts []ShapeOption
		switch flags & 3 {
		case 1:
			opts = append(opts, WithDirection(DirectionLTR))
		case 2:
			opts = append(opts, WithDirection(DirectionRTL))
		}
		if flags&4 != 0 {
			opts = append(opts, WithLanguage("tr"))
		}
		if flags&8 != 0 {
			opts = append(opts, WithFeatures(Feature{MakeTag("kern"), 0}))
		}
		if flags&0x10 != 0 {
			opts = append(opts, WithFeatures(Feature{MakeTag("liga"), 0}, Feature{MakeTag("sups"), 1}))
		}
		if flags&0x20 != 0 {
			opts = append(opts, WithOrigins())
		}
		if flags&0x40 != 0 {
			opts = append(opts, WithScript("Latn"))
		}
		if flags&0x80 != 0 {
			opts = append(opts, WithFeatures(Feature{MakeTag("salt"), 2}))
		}
		if d := p.check(text, face, opts...); d != "" {
			t.Fatalf("%s", d)
		}
	})
}
