package onefont

import (
	"encoding/binary"
	"errors"
	"recursiveai.org/go/onefont/internal/otlayout"
	"reflect"
	"strings"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

func be16(vals ...int) []byte {
	var b []byte
	for _, v := range vals {
		b = binary.BigEndian.AppendUint16(b, uint16(v))
	}
	return b
}

func join(parts ...[]byte) []byte {
	var b []byte
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

// layoutBlob builds a GSUB or GPOS table with one DFLT script, one feature
// and one lookup of the given type whose only subtable is sub.
func layoutBlob(feature string, lookupType int, sub []byte) []byte {
	langSys := be16(0, 0xFFFF, 1, 0)
	script := join(be16(4, 0), langSys)
	scriptList := join(be16(1), []byte("DFLT"), be16(8), script)
	feat := be16(0, 1, 0)
	featureList := join(be16(1), []byte(feature), be16(8), feat)
	lookup := join(be16(lookupType, 0, 1, 8), sub)
	lookupList := join(be16(1, 4), lookup)
	hdr := 10
	return join(be16(1, 0, hdr, hdr+len(scriptList), hdr+len(scriptList)+len(featureList)),
		scriptList, featureList, lookupList)
}

// withTables returns font with the extra tables added to its directory.
func withTables(t testing.TB, font []byte, extra ...fonttest.Table) []byte {
	f, err := Parse(font)
	if err != nil {
		t.Fatal(err)
	}
	var ts []fonttest.Table
	for _, tag := range f.Tags() {
		ts = append(ts, fonttest.Table{Tag: tag.String(), Data: f.Table(tag)})
	}
	return fonttest.Assemble(0x00010000, append(ts, extra...))
}

// ligatureFont maps the sequence A B to glyph 6 with liga and kerns A before
// B by -50 with kern.
func ligatureFont(t testing.TB) *Face {
	coverage := be16(1, 1, 1)
	lig := be16(6, 2, 2)
	ligSet := join(be16(1, 4), lig)
	liga := join(be16(1, 8, 1, 8+len(coverage)), coverage, ligSet)
	pairSet := be16(1, 2, 0xFFCE)
	kern := join(be16(1, 12, 0x0004, 0, 1, 12+len(coverage)), coverage, pairSet)
	data := withTables(t, fonttest.TrueType(),
		fonttest.Table{Tag: "GSUB", Data: layoutBlob("liga", 4, liga)},
		fonttest.Table{Tag: "GPOS", Data: layoutBlob("kern", 2, kern)})
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func shapeString(t *testing.T, f Font, text string, opts ...ShapeOption) *Run {
	t.Helper()
	r, err := Shape(text, f, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestShapeMapsAndClusters(t *testing.T) {
	f, _ := Parse(fonttest.TrueType())
	r := shapeString(t, f, "A😀é")
	if want := []GlyphID{1, 3, 0}; !reflect.DeepEqual(r.Glyphs, want) {
		t.Errorf("glyphs %v, want %v", r.Glyphs, want)
	}
	// The emoji is four bytes; clusters are byte offsets.
	if want := []int{0, 1, 5}; !reflect.DeepEqual(r.Clusters, want) {
		t.Errorf("clusters %v, want %v", r.Clusters, want)
	}
	for i, g := range r.Glyphs {
		if r.AdvanceX[i] != f.Advance(g) {
			t.Errorf("advance %d = %d, want %d", i, r.AdvanceX[i], f.Advance(g))
		}
	}
	if r.Direction != DirectionLTR || r.Script != "Latn" {
		t.Errorf("direction %v script %q", r.Direction, r.Script)
	}
}

func TestShapeEmptyAndErrors(t *testing.T) {
	f, _ := Parse(fonttest.TrueType())
	if r := shapeString(t, f, ""); r.Len() != 0 {
		t.Errorf("empty text gave %d glyphs", r.Len())
	}
	if _, err := Shape("A", nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil font: %v", err)
	}
	var nf *Face
	if _, err := Shape("A", nf); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil face: %v", err)
	}
	var ni *Instance
	if _, err := Shape("A", ni); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("nil instance: %v", err)
	}
	// Invalid UTF-8 shapes as U+FFFD, one per bad byte.
	r := shapeString(t, f, "A\xff\xfeB")
	if want := []int{0, 1, 2, 3}; !reflect.DeepEqual(r.Clusters, want) {
		t.Errorf("clusters %v, want %v", r.Clusters, want)
	}
}

func TestShapeLigatureKernAndClusters(t *testing.T) {
	f := ligatureFont(t)
	// A B becomes the ligature glyph 6 with A's cluster; the A after it is
	// untouched.
	r := shapeString(t, f, "ABA")
	if want := []GlyphID{6, 1}; !reflect.DeepEqual(r.Glyphs, want) {
		t.Fatalf("glyphs %v, want %v", r.Glyphs, want)
	}
	if want := []int{0, 2}; !reflect.DeepEqual(r.Clusters, want) {
		t.Errorf("clusters %v, want %v", r.Clusters, want)
	}
	// With liga off the kern pair applies: A's advance shrinks by 50.
	off, _ := ParseFeature("-liga")
	r = shapeString(t, f, "AB", WithFeatures(off))
	if want := []GlyphID{1, 2}; !reflect.DeepEqual(r.Glyphs, want) {
		t.Fatalf("glyphs %v, want %v", r.Glyphs, want)
	}
	if got, want := r.AdvanceX[0], f.Advance(1)-50; got != want {
		t.Errorf("kerned advance %d, want %d", got, want)
	}
	kernOff, _ := ParseFeature("kern=0")
	r = shapeString(t, f, "AB", WithFeatures(off, kernOff))
	if got, want := r.AdvanceX[0], f.Advance(1); got != want {
		t.Errorf("unkerned advance %d, want %d", got, want)
	}
}

func TestShapeRTLIsVisualOrder(t *testing.T) {
	f, _ := Parse(fonttest.TrueType())
	r := shapeString(t, f, "A😀B", WithDirection(DirectionRTL))
	if want := []GlyphID{2, 3, 1}; !reflect.DeepEqual(r.Glyphs, want) {
		t.Errorf("glyphs %v, want %v", r.Glyphs, want)
	}
	if want := []int{5, 1, 0}; !reflect.DeepEqual(r.Clusters, want) {
		t.Errorf("clusters %v, want %v", r.Clusters, want)
	}
	if r.Direction != DirectionRTL {
		t.Error("direction not RTL")
	}
	// Auto direction reads the first strong character.
	r = shapeString(t, f, "\u05d0A")
	if r.Direction != DirectionRTL || r.Script != "Hebr" {
		t.Errorf("auto: %v %q", r.Direction, r.Script)
	}
}

func TestShapeZWJAndMarksJoinCluster(t *testing.T) {
	f, _ := Parse(fonttest.TrueType())
	r := shapeString(t, f, "A\u200dB\u0301C")
	// A, B, acute (unmapped here), C (unmapped). The font has no space glyph
	// to stand in for the zero width joiner, so it leaves no glyph, as in
	// hb-shape, and the acute keeps the cluster of the letter it follows.
	if want := []int{0, 4, 4, 7}; !reflect.DeepEqual(r.Clusters, want) {
		t.Errorf("clusters %v, want %v", r.Clusters, want)
	}
}

func TestShaperReuse(t *testing.T) {
	f := ligatureFont(t)
	s := NewShaper()
	var reused, fresh Run
	texts := []string{"ABC", "CBA", "ABABAB", "", "A", "ABC"}
	for _, text := range texts {
		if err := s.Shape(&reused, text, f); err != nil {
			t.Fatal(err)
		}
		if err := NewShaper().Shape(&fresh, text, f); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(reused.Glyphs, fresh.Glyphs) || !reflect.DeepEqual(reused.Clusters, fresh.Clusters) ||
			!reflect.DeepEqual(reused.AdvanceX, fresh.AdvanceX) || !reflect.DeepEqual(reused.OffsetX, fresh.OffsetX) {
			t.Errorf("%q: reused buffer differs from a fresh one", text)
		}
	}
}

func TestShapeWarmDoesNotAllocate(t *testing.T) {
	f := ligatureFont(t)
	s := NewShaper()
	var run Run
	text := strings.Repeat("ABCDEF AB", 20)
	liga, _ := ParseFeature("liga")
	s.Shape(&run, text, f, WithLanguage("en"), WithFeatures(liga))
	n := testing.AllocsPerRun(50, func() {
		s.Shape(&run, text, f, WithLanguage("en"), WithFeatures(liga))
	})
	if n != 0 {
		t.Errorf("a warm Shape allocated %v times", n)
	}
}

func TestPlanCacheKeys(t *testing.T) {
	f := ligatureFont(t)
	s := NewShaper()
	var run Run
	off, _ := ParseFeature("-liga")
	// Alternating feature sets must not leak one plan into the other.
	for range 3 {
		s.Shape(&run, "AB", f)
		if len(run.Glyphs) != 1 {
			t.Fatalf("liga on: %v", run.Glyphs)
		}
		s.Shape(&run, "AB", f, WithFeatures(off))
		if len(run.Glyphs) != 2 {
			t.Fatalf("liga off: %v", run.Glyphs)
		}
	}
	// More distinct plans than the cache holds still shape correctly.
	for i := range 3 * planCacheSize {
		lang := string(rune('a'+i%26)) + string(rune('a'+i/26))
		s.Shape(&run, "AB", f, WithLanguage(lang))
		if len(run.Glyphs) != 1 {
			t.Fatalf("language %q: %v", lang, run.Glyphs)
		}
	}
}

func TestShapeScriptOption(t *testing.T) {
	f, _ := Parse(fonttest.TrueType())
	for code, want := range map[string]string{"Hebr": "Hebr", "hebr": "Hebr", "HEBR": "Hebr", "Xxxx": "Latn", "": "Latn"} {
		r := shapeString(t, f, "AB", WithScript(code))
		if r.Script != want {
			t.Errorf("WithScript(%q): script %q, want %q", code, r.Script, want)
		}
	}
	if r := shapeString(t, f, "123 !"); r.Script != "Zyyy" {
		t.Errorf("common text: script %q", r.Script)
	}
}

func TestParseFeature(t *testing.T) {
	for in, want := range map[string]Feature{
		"liga": {MakeTag("liga"), 1}, "-kern": {MakeTag("kern"), 0}, "salt=2": {MakeTag("salt"), 2},
	} {
		if got, err := ParseFeature(in); err != nil || got != want {
			t.Errorf("ParseFeature(%q) = %v, %v", in, got, err)
		}
	}
	if _, err := ParseFeature("liga[1:3]"); err == nil {
		t.Error("range accepted")
	}
}

func TestRunAll(t *testing.T) {
	f, _ := Parse(fonttest.TrueType())
	r := shapeString(t, f, "ABC")
	n := 0
	for i, g := range r.All() {
		if g.Glyph != r.Glyphs[i] || g.Cluster != r.Clusters[i] {
			t.Errorf("glyph %d differs", i)
		}
		n++
	}
	if n != 3 || r.Width() != r.AdvanceX[0]+r.AdvanceX[1]+r.AdvanceX[2] {
		t.Errorf("n=%d width=%d", n, r.Width())
	}
}

func TestChainShapeRuns(t *testing.T) {
	a, _ := Parse(fonttest.TrueType())
	// Font 0 is nil, so the uncovered Z falls to it and cannot be shaped: the
	// error is yielded, with the run's range, and the iteration ends.
	chain := NewFallbackChain(nil, a)
	var ok [][]int
	var failed ShapedRun
	var failure error
	for sr, err := range chain.ShapeRuns(NewShaper(), "AZB") {
		if err != nil {
			failed, failure = sr, err
			continue
		}
		ok = append(ok, append([]int(nil), sr.Run.Clusters...))
	}
	if want := [][]int{{0}}; !reflect.DeepEqual(ok, want) {
		t.Errorf("shaped runs %v, want %v", ok, want)
	}
	if !errors.Is(failure, ErrInvalidArgument) || failed.Start != 1 || failed.End != 2 || failed.Font != 0 || failed.Run != nil {
		t.Errorf("failure %v on %+v", failure, failed)
	}
	// No fonts at all is an error for a non-empty text, nothing for an empty one.
	for _, text := range []string{"A", ""} {
		n, errs := 0, 0
		for _, err := range NewFallbackChain().ShapeRuns(NewShaper(), text) {
			n++
			if errors.Is(err, ErrInvalidArgument) {
				errs++
			}
		}
		if (text == "") != (n == 0) || errs != n {
			t.Errorf("empty chain, text %q: %d yields, %d errors", text, n, errs)
		}
	}
}

// A zero-value Shaper works, and agrees with one from NewShaper over reuse:
// its glyph callbacks belong to the Shaper itself, not to a discarded copy.
func TestZeroShaperAgreesWithNewShaper(t *testing.T) {
	f := ligatureFont(t)
	var zero Shaper
	fresh := NewShaper()
	var a, b Run
	for _, text := range []string{"AB", "A", "ABAB", "xAB", "AB"} {
		if err := zero.Shape(&a, text, f); err != nil {
			t.Fatal(err)
		}
		if err := fresh.Shape(&b, text, f); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%q: zero Shaper %+v, NewShaper %+v", text, a, b)
		}
	}
	// The ligature formed, so the coverage callback saw this face.
	if err := zero.Shape(&a, "AB", f); err != nil || !reflect.DeepEqual(a.Glyphs, []GlyphID{6}) {
		t.Errorf("zero Shaper glyphs %v (%v), want the ligature", a.Glyphs, err)
	}
	var zk Shaper
	if got, want := zk.Kerning(f, 1, 2), NewShaper().Kerning(f, 1, 2); got != want {
		t.Errorf("Kerning: zero Shaper %d, NewShaper %d", got, want)
	}
}

// Without glyph classes in GDEF the shaper guesses them from the characters:
// marks are marks and every other glyph a base, so a lookup flag that skips
// bases or marks has something to test.
func TestGuessedGlyphClasses(t *testing.T) {
	f, _ := Parse(fonttest.TrueType())
	s := NewShaper()
	s.face = f
	s.text.Runes = []rune{'A', 0x300}
	s.text.Src = []int32{0, 1}
	s.cluster = []uint32{0, 1}
	s.buf.Reset()
	s.mapGlyphs(false, true)
	if p := s.buf.Props[0]; p&otlayout.PropBase == 0 || p&otlayout.PropMark != 0 {
		t.Errorf("A props %#x, want base", p)
	}
	if p := s.buf.Props[1]; p&otlayout.PropMark == 0 || p&otlayout.PropBase != 0 {
		t.Errorf("U+0300 props %#x, want mark", p)
	}
	s.buf.Reset()
	s.mapGlyphs(false, false)
	if p := s.buf.Props[0]; p&otlayout.PropBase != 0 {
		t.Errorf("with GDEF classes the shaper leaves bases to GDEF, props %#x", p)
	}
}

// A text that starts with a mark, turned around to be shaped the way its
// script reads, has marks of two clusters next to each other; ordering them
// makes one cluster of the two.
func TestMarksOrderedAcrossClustersMerge(t *testing.T) {
	f, err := Parse(fonttest.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	r := shapeString(t, f, "\u07f2 \u07ec", WithScript("Thai"), WithDirection(DirectionRTL))
	for i := 1; i < len(r.Clusters); i++ {
		if r.Clusters[i] > r.Clusters[i-1] {
			t.Fatalf("clusters of a right-to-left run rise: %v", r.Clusters)
		}
	}
}
