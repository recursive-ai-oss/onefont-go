// Command ucdgen generates the Unicode property tables in internal/ucd from
// the Unicode Character Database.
//
// It reads the UCD files of one pinned release, checking each against a
// recorded SHA-256, and writes compact two-stage lookup tables as Go source.
// Files are fetched from unicode.org into a cache directory the first time
// they are needed.
//
// Usage, from the tools directory:
//
//	go run ./ucdgen            # write ../internal/ucd/*_gen.go
//	go run ./ucdgen -check     # regenerate in memory and compare with the checked-in files
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"go/format"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	unicodeVersion = "17.0.0"
	baseURL        = "https://www.unicode.org/Public/17.0.0/ucd/"
	maxRune        = 0x10FFFF
)

// sources pins every input file of the release by SHA-256.
var sources = map[string]string{
	"BidiBrackets.txt":                     "dadbaf38a0d0246e5b805bf8725cb81b7c621f93d030595635f5ba2c2f179428",
	"UnicodeData.txt":                      "2e1efc1dcb59c575eedf5ccae60f95229f706ee6d031835247d843c11d96470c",
	"DerivedNormalizationProps.txt":        "71fd6a206a2c0cdd41feb6b7f656aa31091db45e9cedc926985d718397f9e488",
	"BidiMirroring.txt":                    "a2f16fb873ab4fcdf3221cb1a8a85a134ddd6ed03603181823ff5206af3741ce",
	"extracted/DerivedBidiClass.txt":       "4867b4b7f0731ed1bfcd34cc6251211ff1542541fce0734b6fbda139ee80b3a4",
	"DerivedCoreProperties.txt":            "24c7fed1195c482faaefd5c1e7eb821c5ee1fb6de07ecdbaa64b56a99da22c08",
	"extracted/DerivedGeneralCategory.txt": "d62e5bab70ca74f099343f71224fa051cb1fdd61a1ab45c0488c44cfc0b6102e",
	"extracted/DerivedJoiningGroup.txt":    "bb67e0c00b88acfa5be633967b66b23326844a86e49c6fde7b57960d3af66cae",
	"extracted/DerivedJoiningType.txt":     "f39ebe974825d6736aee15582250307aa532b2cfab3caf3f86bd23fddc9c5c4d",
	"EastAsianWidth.txt":                   "ea7ce50f3444a050333448dffef1cadd9325af55cbb764b4a2280faf52170a33",
	"emoji/emoji-data.txt":                 "2cb2bb9455cda83e8481541ecf5b6dfda66a3bb89efa3fa7c5297eccf607b72b",
	"auxiliary/GraphemeBreakProperty.txt":  "d6b51d1d2ae5c33b451b7ed994b48f1f4dc62b2272a5831e7fd418514a6bae89",
	"IndicPositionalCategory.txt":          "68cedc29a7e57f984d90fe2c7712f2e6d0c717e253db219607daea8997d6c480",
	"IndicSyllabicCategory.txt":            "3fc122f4cf58b0c19268d5f810263b04ab4e1e67743386ec0e0ada9c76aec5be",
	"LineBreak.txt":                        "e6a18fa91f8f6a6f8e534b1d3f128c21ada45bfe152eb6b1bcc5e15fd8ac92e6",
	"PropertyValueAliases.txt":             "64e9a5f76f7a1e8b5a47d6a1f9a26522a251208f5276bdfa1559dac7cf2e827a",
	"ScriptExtensions.txt":                 "ec2107e58825a1586acee8e0911ce18260394ac8b87e535ca325f1ccbeb06bc6",
	"Scripts.txt":                          "9f5e50d3abaee7d6ce09480f325c706f485ae3240912527e651954d2d6b035bf",
	"auxiliary/SentenceBreakProperty.txt":  "871c0c985ad95125e25b302414065a10839d068970bceb383ecec138f22a0a18",
	"auxiliary/WordBreakProperty.txt":      "72274cac1e6b919507db35655c3e175aa27274668a1ece95c28d2069f2ad9852",
}

func main() {
	cache := flag.String("cache", filepath.Join(os.TempDir(), "onefont-ucd-"+unicodeVersion), "directory holding the downloaded UCD files")
	out := flag.String("out", "../internal/ucd", "directory of the generated Go files")
	check := flag.Bool("check", false, "regenerate in memory and compare with the files in -out instead of writing them")
	flag.Parse()

	g := &generator{cache: *cache, files: map[string]*output{}}
	if err := g.run(); err != nil {
		fmt.Fprintln(os.Stderr, "ucdgen:", err)
		os.Exit(1)
	}
	names := make([]string, 0, len(g.files))
	for n := range g.files {
		names = append(names, n)
	}
	sort.Strings(names)
	bad := false
	for _, n := range names {
		src, err := g.files[n].render()
		if err != nil {
			fmt.Fprintln(os.Stderr, "ucdgen:", n+":", err)
			os.Exit(1)
		}
		path := filepath.Join(*out, n)
		if *check {
			have, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(have, src) {
				fmt.Fprintf(os.Stderr, "ucdgen: %s is out of date\n", path)
				bad = true
			}
			continue
		}
		if err := os.WriteFile(path, src, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "ucdgen:", err)
			os.Exit(1)
		}
	}
	if bad {
		os.Exit(1)
	}
	if *check {
		fmt.Println("ucdgen: generated files match")
	}
}

// ---- inputs ----

type generator struct {
	cache   string
	files   map[string]*output
	aliases map[string]map[string]alias // PVA property -> any name -> names
}

type alias struct{ short, long string }

// output accumulates one generated Go file.
type output struct {
	name    string
	sources []string
	body    bytes.Buffer
}

func (g *generator) out(name string) *output {
	o := g.files[name]
	if o == nil {
		o = &output{name: name}
		g.files[name] = o
	}
	return o
}

func (o *output) use(file string) {
	for _, s := range o.sources {
		if s == file {
			return
		}
	}
	o.sources = append(o.sources, file)
}

func (o *output) render() ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by tools/ucdgen from the Unicode Character Database %s; DO NOT EDIT.\n//\n", unicodeVersion)
	fmt.Fprintf(&b, "// Sources, under %s:\n", baseURL)
	srcs := append([]string(nil), o.sources...)
	sort.Strings(srcs)
	for _, s := range srcs {
		fmt.Fprintf(&b, "//\t%s\tsha256 %s\n", s, sources[s])
	}
	b.WriteString("//\n")
	b.WriteString("// The data derives from files copyright © 1991-2026 Unicode, Inc., used under the\n")
	b.WriteString("// Unicode License v3 (https://www.unicode.org/license.txt). The copyright and\n")
	b.WriteString("// permission notice is in LICENSE-UNICODE at the root of this module.\n\n")
	b.WriteString("package ucd\n\n")
	b.Write(o.body.Bytes())
	return format.Source(b.Bytes())
}

// fetch returns the contents of a pinned UCD file, downloading it into the
// cache on first use and verifying its SHA-256 every time.
func (g *generator) fetch(name string) ([]byte, error) {
	want, ok := sources[name]
	if !ok {
		return nil, fmt.Errorf("%s is not a pinned source", name)
	}
	path := filepath.Join(g.cache, filepath.FromSlash(name))
	data, err := os.ReadFile(path)
	if err != nil {
		resp, err := http.Get(baseURL + name)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("fetch %s: %s", name, resp.Status)
		}
		if data, err = io.ReadAll(resp.Body); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return nil, err
		}
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != want {
		return nil, fmt.Errorf("%s: sha256 %s, want %s", name, got, want)
	}
	return data, nil
}

// record is one data line (or @missing line) of a UCD file.
type record struct {
	lo, hi rune
	f      []string // fields after the range
}

func parseRange(s string) (lo, hi rune, err error) {
	a, b, found := strings.Cut(s, "..")
	l, err := strconv.ParseUint(strings.TrimSpace(a), 16, 32)
	if err != nil {
		return 0, 0, err
	}
	h := l
	if found {
		if h, err = strconv.ParseUint(strings.TrimSpace(b), 16, 32); err != nil {
			return 0, 0, err
		}
	}
	if h > maxRune || l > h {
		return 0, 0, fmt.Errorf("bad range %q", s)
	}
	return rune(l), rune(h), nil
}

// readFile returns the @missing defaults and the data records of a file.
func (g *generator) readFile(name string, out *output) (missing, data []record, err error) {
	raw, err := g.fetch(name)
	if err != nil {
		return nil, nil, err
	}
	if out != nil {
		out.use(name)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		isMissing := false
		if rest, ok := strings.CutPrefix(line, "# @missing:"); ok {
			line, isMissing = rest, true
		} else if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, ";")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		lo, hi, err := parseRange(parts[0])
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %q: %v", name, line, err)
		}
		r := record{lo, hi, parts[1:]}
		if isMissing {
			missing = append(missing, r)
		} else {
			data = append(data, r)
		}
	}
	return missing, data, nil
}

// loadAliases reads PropertyValueAliases.txt: for each property, every
// spelling of a value maps to its short and long names.
func (g *generator) loadAliases() error {
	raw, err := g.fetch("PropertyValueAliases.txt")
	if err != nil {
		return err
	}
	g.aliases = map[string]map[string]alias{}
	for _, line := range strings.Split(string(raw), "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		p := strings.Split(line, ";")
		for i := range p {
			p[i] = strings.TrimSpace(p[i])
		}
		if len(p) < 3 {
			continue
		}
		m := g.aliases[p[0]]
		if m == nil {
			m = map[string]alias{}
			g.aliases[p[0]] = m
		}
		a := alias{short: p[1], long: p[2]}
		if p[0] == "ccc" { // numeric classes carry the number first
			continue
		}
		for _, n := range p[1:] {
			m[n] = a
		}
	}
	return nil
}

// ---- property tables ----

type propDef struct {
	typ    string // Go type name, also the accessor prefix
	prefix string // constant prefix
	file   string // source file
	out    string // generated file
	pva    string // PropertyValueAliases property key
	long   bool   // name values by their long names
	prop   string // the property named in field 1 of each line (emoji-data, DerivedCoreProperties), or ""
	doc    string
}

var defs = []propDef{
	{"BidiClass", "BC", "extracted/DerivedBidiClass.txt", "bidi_gen.go", "bc", false, "", "BidiClass is the Bidi_Class property: the character class UAX #9 resolves."},
	{"LineBreak", "LB", "LineBreak.txt", "linebreak_gen.go", "lb", false, "", "LineBreak is the Line_Break property (UAX #14)."},
	{"EastAsianWidth", "EA", "EastAsianWidth.txt", "linebreak_gen.go", "ea", false, "", "EastAsianWidth is the East_Asian_Width property (UAX #11)."},
	{"GeneralCategory", "GC", "extracted/DerivedGeneralCategory.txt", "category_gen.go", "gc", false, "", "GeneralCategory is the General_Category property."},
	{"GraphemeBreak", "GCB", "auxiliary/GraphemeBreakProperty.txt", "segment_gen.go", "GCB", true, "", "GraphemeBreak is the Grapheme_Cluster_Break property (UAX #29)."},
	{"WordBreak", "WB", "auxiliary/WordBreakProperty.txt", "segment_gen.go", "WB", true, "", "WordBreak is the Word_Break property (UAX #29)."},
	{"SentenceBreak", "SB", "auxiliary/SentenceBreakProperty.txt", "segment_gen.go", "SB", true, "", "SentenceBreak is the Sentence_Break property (UAX #29)."},
	{"ConjunctBreak", "InCB", "DerivedCoreProperties.txt", "segment_gen.go", "InCB", true, "InCB", "ConjunctBreak is the Indic_Conjunct_Break property, used by grapheme rule GB9c."},
	{"Script", "Script", "Scripts.txt", "script_gen.go", "sc", false, "", "Script is the Script property, named by its ISO 15924 code."},
	{"IndicSyllabicCategory", "InSC", "IndicSyllabicCategory.txt", "indic_gen.go", "InSC", true, "", "IndicSyllabicCategory is the Indic_Syllabic_Category property."},
	{"IndicPositionalCategory", "InPC", "IndicPositionalCategory.txt", "indic_gen.go", "InPC", true, "", "IndicPositionalCategory is the Indic_Positional_Category property."},
	{"JoiningType", "JT", "extracted/DerivedJoiningType.txt", "joining_gen.go", "jt", false, "", "JoiningType is the Joining_Type property."},
	{"JoiningGroup", "JG", "extracted/DerivedJoiningGroup.txt", "joining_gen.go", "jg", true, "", "JoiningGroup is the Joining_Group property."},
}

func (g *generator) canon(def propDef, raw string) (string, error) {
	a, ok := g.aliases[def.pva][raw]
	if !ok {
		return "", fmt.Errorf("%s: unknown value %q", def.file, raw)
	}
	if def.long {
		return a.long, nil
	}
	return a.short, nil
}

// buildValues reads a property file and returns the value names (index 0 is
// the default) and the value index of every code point.
func (g *generator) buildValues(def propDef, o *output) ([]string, []uint16, error) {
	missing, data, err := g.readFile(def.file, o)
	if err != nil {
		return nil, nil, err
	}
	vf := 0 // index of the value field
	if def.prop != "" {
		vf = 1
		var kept []record
		for _, r := range data {
			if r.f[0] == def.prop {
				kept = append(kept, r)
			}
		}
		data = kept
		var km []record
		for _, r := range missing {
			if len(r.f) > 0 && r.f[0] == def.prop {
				km = append(km, r)
			}
		}
		missing = km
	}
	type span struct {
		lo, hi rune
		v      string
	}
	var spans []span
	for _, r := range missing {
		v, err := g.canon(def, r.f[len(r.f)-1])
		if err != nil {
			return nil, nil, err
		}
		spans = append(spans, span{r.lo, r.hi, v})
	}
	if len(spans) == 0 {
		// DerivedGeneralCategory lists unassigned code points itself, with no
		// @missing line; its default is Cn.
		if def.typ != "GeneralCategory" {
			return nil, nil, fmt.Errorf("%s: no overall default", def.file)
		}
		spans = append(spans, span{0, maxRune, "Cn"})
	}
	if spans[0].lo != 0 || spans[0].hi != maxRune {
		return nil, nil, fmt.Errorf("%s: first default is not overall", def.file)
	}
	for _, r := range data {
		v, err := g.canon(def, r.f[vf])
		if err != nil {
			return nil, nil, err
		}
		spans = append(spans, span{r.lo, r.hi, v})
	}
	names := []string{spans[0].v}
	seen := map[string]bool{spans[0].v: true}
	var rest []string
	for _, s := range spans {
		if !seen[s.v] {
			seen[s.v] = true
			rest = append(rest, s.v)
		}
	}
	sort.Strings(rest)
	names = append(names, rest...)
	index := map[string]uint16{}
	for i, n := range names {
		index[n] = uint16(i)
	}
	vals := make([]uint16, maxRune+1)
	for _, s := range spans {
		for c := s.lo; c <= s.hi; c++ {
			vals[c] = index[s.v]
		}
	}
	return names, vals, nil
}

func (g *generator) emitProp(def propDef) error {
	o := g.out(def.out)
	names, vals, err := g.buildValues(def, o)
	if err != nil {
		return err
	}
	if len(names) > 255 {
		return fmt.Errorf("%s: %d values", def.typ, len(names))
	}
	w := &o.body
	fmt.Fprintf(w, "// %s\ntype %s uint8\n\n// Values of %s.\nconst (\n", def.doc, def.typ, def.typ)
	for i, n := range names {
		fmt.Fprintf(w, "\t%s_%s = %d\n", def.prefix, n, i)
	}
	fmt.Fprintf(w, "\tnum%s = %d\n)\n\n", def.typ, len(names))
	if def.typ == "Script" {
		fmt.Fprintf(w, "var scriptCodes = [...]string{")
		for _, n := range names {
			fmt.Fprintf(w, "%q, ", n)
		}
		fmt.Fprintf(w, "}\n\n// Code returns the ISO 15924 code of s, such as \"Latn\".\nfunc (s Script) Code() string {\n\tif int(s) < len(scriptCodes) {\n\t\treturn scriptCodes[s]\n\t}\n\treturn \"Zzzz\"\n}\n\n")
		fmt.Fprintf(w, "// ScriptFromCode returns the script with the given ISO 15924 code and whether it exists.\nfunc ScriptFromCode(code string) (Script, bool) {\n\tfor i, c := range scriptCodes {\n\t\tif c == code {\n\t\t\treturn Script(i), true\n\t\t}\n\t}\n\treturn Script_Zzzz, false\n}\n\n")
	}
	lname := lowerFirst(def.typ)
	emitTable(w, lname+"Table", vals, 8)
	fmt.Fprintf(w, "// %sOf returns the %s of r; code points outside the Unicode range get the default value.\nfunc %sOf(r rune) %s { return %s(%sTable.Get(r)) }\n\n", def.typ, def.typ, def.typ, def.typ, def.typ, lname)
	return nil
}

// lowerFirst lowercases the first letter of an ASCII identifier.
func lowerFirst(s string) string { return string(s[0]|0x20) + s[1:] }

// emitTable packs vals into a two-stage table, choosing the block size that
// makes it smallest, and writes it as Go source.
func emitTable(w *bytes.Buffer, name string, vals []uint16, bits int) {
	elem := bits / 8
	bestShift, bestSize := 0, -1
	var bestIdx []uint16
	var bestBlk []uint16
	for shift := 4; shift <= 9; shift++ {
		bs := 1 << shift
		var idx []uint16
		var blk []uint16
		seen := map[string]uint16{}
		for start := 0; start < len(vals); start += bs {
			end := start + bs
			var chunk []uint16
			if end > len(vals) {
				chunk = make([]uint16, bs)
				copy(chunk, vals[start:])
			} else {
				chunk = vals[start:end]
			}
			key := fmt.Sprint(chunk)
			id, ok := seen[key]
			if !ok {
				id = uint16(len(blk) / bs)
				seen[key] = id
				blk = append(blk, chunk...)
			}
			idx = append(idx, id)
		}
		size := len(idx)*2 + len(blk)*elem
		if bestSize < 0 || size < bestSize {
			bestSize, bestShift, bestIdx, bestBlk = size, shift, idx, blk
		}
	}
	fmt.Fprintf(w, "var %sIdx = [...]uint16{", name)
	for i, v := range bestIdx {
		if i%16 == 0 {
			w.WriteString("\n")
		}
		fmt.Fprintf(w, "%d, ", v)
	}
	fmt.Fprintf(w, "\n}\n\nvar %sBlk = [...]uint%d{", name, bits)
	for i, v := range bestBlk {
		if i%16 == 0 {
			w.WriteString("\n")
		}
		fmt.Fprintf(w, "%d, ", v)
	}
	fmt.Fprintf(w, "\n}\n\nvar %s = Table%d{shift: %d, idx: %sIdx[:], blk: %sBlk[:]}\n\n", name, bits, bestShift, name, name)
}

// ---- special tables ----

func (g *generator) emitExtPict() error {
	o := g.out("segment_gen.go")
	_, data, err := g.readFile("emoji/emoji-data.txt", o)
	if err != nil {
		return err
	}
	vals := make([]uint16, maxRune+1)
	for _, r := range data {
		if r.f[0] == "Extended_Pictographic" {
			for c := r.lo; c <= r.hi; c++ {
				vals[c] = 1
			}
		}
	}
	w := &o.body
	emitTable(w, "extendedPictographicTable", vals, 8)
	w.WriteString("// ExtendedPictographic reports whether r has the Extended_Pictographic property.\nfunc ExtendedPictographic(r rune) bool { return extendedPictographicTable.Get(r) != 0 }\n\n")
	return nil
}

func (g *generator) emitScriptExtensions() error {
	o := g.out("script_gen.go")
	_, data, err := g.readFile("ScriptExtensions.txt", o)
	if err != nil {
		return err
	}
	var lists [][]string
	listIndex := map[string]uint16{}
	vals := make([]uint16, maxRune+1)
	for _, r := range data {
		codes := strings.Fields(r.f[0])
		var names []string
		for _, c := range codes {
			a, ok := g.aliases["sc"][c]
			if !ok {
				return fmt.Errorf("ScriptExtensions.txt: unknown script %q", c)
			}
			names = append(names, a.short)
		}
		key := strings.Join(names, " ")
		id, ok := listIndex[key]
		if !ok {
			lists = append(lists, names)
			id = uint16(len(lists)) // index 0 means "no entry"
			listIndex[key] = id
		}
		for c := r.lo; c <= r.hi; c++ {
			vals[c] = id
		}
	}
	w := &o.body
	w.WriteString("var scriptExtensionLists = [...][]Script{\n\tnil,\n")
	for _, l := range lists {
		w.WriteString("\t{")
		for i, n := range l {
			if i > 0 {
				w.WriteString(", ")
			}
			fmt.Fprintf(w, "Script_%s", n)
		}
		w.WriteString("},\n")
	}
	w.WriteString("}\n\n")
	if len(lists) < 256 {
		emitTable(w, "scriptExtensionsTable", vals, 8)
		w.WriteString("// ScriptExtensionsOf returns the Script_Extensions of r, or nil when r has none\n// listed, in which case its script is just ScriptOf(r). The result is shared\n// and must not be modified.\nfunc ScriptExtensionsOf(r rune) []Script { return scriptExtensionLists[scriptExtensionsTable.Get(r)] }\n\n")
	} else {
		emitTable(w, "scriptExtensionsTable", vals, 16)
		w.WriteString("// ScriptExtensionsOf returns the Script_Extensions of r, or nil when r has none\n// listed, in which case its script is just ScriptOf(r). The result is shared\n// and must not be modified.\nfunc ScriptExtensionsOf(r rune) []Script { return scriptExtensionLists[scriptExtensionsTable.Get(r)] }\n\n")
	}
	return nil
}

func (g *generator) emitBrackets() error {
	o := g.out("bidi_gen.go")
	_, data, err := g.readFile("BidiBrackets.txt", o)
	if err != nil {
		return err
	}
	sort.Slice(data, func(i, j int) bool { return data[i].lo < data[j].lo })
	w := &o.body
	w.WriteString("var brackets = [...]Bracket{\n")
	for _, r := range data {
		pair, err := strconv.ParseUint(r.f[0], 16, 32)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "\t{0x%04X, 0x%04X, %v},\n", r.lo, pair, r.f[1] == "o")
	}
	w.WriteString("}\n\n")

	_, data, err = g.readFile("BidiMirroring.txt", o)
	if err != nil {
		return err
	}
	sort.Slice(data, func(i, j int) bool { return data[i].lo < data[j].lo })
	w.WriteString("var mirrors = [...][2]rune{\n")
	for _, r := range data {
		m, err := strconv.ParseUint(r.f[0], 16, 32)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "\t{0x%04X, 0x%04X},\n", r.lo, m)
	}
	w.WriteString("}\n\n")
	return nil
}

func (g *generator) run() error {
	if err := g.loadAliases(); err != nil {
		return err
	}
	for _, def := range defs {
		if err := g.emitProp(def); err != nil {
			return err
		}
	}
	if err := g.emitExtPict(); err != nil {
		return err
	}
	if err := g.emitScriptExtensions(); err != nil {
		return err
	}
	if err := g.emitBrackets(); err != nil {
		return err
	}
	return g.emitNormalization()
}

// emitNormalization writes Canonical_Combining_Class, the canonical
// decomposition mappings and the primary composition pairs (canonical
// decompositions of two characters that are not excluded from composition).
// The excluded pairs in the Hebrew presentation forms block are kept apart:
// shaping composes them even though normalization does not.
func (g *generator) emitNormalization() error {
	o := g.out("normalization_gen.go")
	_, excl, err := g.readFile("DerivedNormalizationProps.txt", o)
	if err != nil {
		return err
	}
	excluded := map[rune]bool{}
	for _, r := range excl {
		if len(r.f) > 0 && r.f[0] == "Full_Composition_Exclusion" {
			for c := r.lo; c <= r.hi; c++ {
				excluded[c] = true
			}
		}
	}
	raw, err := g.fetch("UnicodeData.txt")
	if err != nil {
		return err
	}
	o.use("UnicodeData.txt")
	ccc := make([]uint16, maxRune+1)
	type decomp struct {
		r  rune
		to []rune
	}
	var decomps []decomp
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Split(line, ";")
		if len(f) < 6 {
			continue
		}
		cp, err := strconv.ParseUint(f[0], 16, 32)
		if err != nil {
			return err
		}
		c, err := strconv.Atoi(f[3])
		if err != nil {
			return err
		}
		ccc[cp] = uint16(c)
		if f[5] == "" || strings.HasPrefix(f[5], "<") {
			continue
		}
		d := decomp{r: rune(cp)}
		for _, h := range strings.Fields(f[5]) {
			v, err := strconv.ParseUint(h, 16, 32)
			if err != nil {
				return err
			}
			d.to = append(d.to, rune(v))
		}
		decomps = append(decomps, d)
	}
	w := &o.body
	emitTable(w, "cccTable", ccc, 8)
	w.WriteString("var decompEntries = [...]decompEntry{\n")
	var pool []rune
	for _, d := range decomps {
		fmt.Fprintf(w, "\t{0x%04X, %d, %d},\n", d.r, len(pool), len(d.to))
		pool = append(pool, d.to...)
	}
	w.WriteString("}\n\nvar decompPool = [...]rune{")
	for i, r := range pool {
		if i%12 == 0 {
			w.WriteString("\n")
		}
		fmt.Fprintf(w, "0x%04X, ", r)
	}
	w.WriteString("\n}\n\n")
	var primary, hebrew []decomp
	for _, d := range decomps {
		if len(d.to) != 2 {
			continue
		}
		switch {
		case !excluded[d.r]:
			primary = append(primary, d)
		case d.r >= 0xFB1D && d.r <= 0xFB4F:
			hebrew = append(hebrew, d)
		}
	}
	for _, set := range []struct {
		name string
		ds   []decomp
	}{{"composePairs", primary}, {"hebrewPairs", hebrew}} {
		ds := set.ds
		sort.Slice(ds, func(i, j int) bool {
			if ds[i].to[0] != ds[j].to[0] {
				return ds[i].to[0] < ds[j].to[0]
			}
			return ds[i].to[1] < ds[j].to[1]
		})
		fmt.Fprintf(w, "var %s = [...]composePair{\n", set.name)
		for _, d := range ds {
			fmt.Fprintf(w, "\t{0x%04X, 0x%04X, 0x%04X},\n", d.to[0], d.to[1], d.r)
		}
		w.WriteString("}\n\n")
	}
	return nil
}
