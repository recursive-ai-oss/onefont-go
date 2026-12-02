package bidi

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// kitDir returns the directory holding the Unicode conformance files, from
// ONEFONT_KIT_DIR (a checkout of the shared conformance suites), or skips.
func kitDir(t testing.TB) string {
	d := os.Getenv("ONEFONT_KIT_DIR")
	if d == "" {
		t.Skip("ONEFONT_KIT_DIR is not set")
	}
	return d
}

var classRune = map[string]rune{
	"L": 'A', "R": 0x5D0, "AL": 0x627, "EN": '0', "ES": '+', "ET": '$', "AN": 0x660,
	"CS": ',', "NSM": 0x300, "BN": 0xAD, "B": 0x2029, "S": '\t', "WS": ' ', "ON": '!',
	"LRE": 0x202A, "LRO": 0x202D, "RLE": 0x202B, "RLO": 0x202E, "PDF": 0x202C,
	"LRI": 0x2066, "RLI": 0x2067, "FSI": 0x2068, "PDI": 0x2069,
}

func fmtLevels(ls []Level) string {
	var sb strings.Builder
	for i, l := range ls {
		if i > 0 {
			sb.WriteByte(' ')
		}
		if l == Removed {
			sb.WriteByte('x')
		} else {
			sb.WriteString(strconv.Itoa(int(l)))
		}
	}
	return sb.String()
}

func fmtOrder(o []int) string {
	var sb strings.Builder
	for i, v := range o {
		if i > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(strconv.Itoa(v))
	}
	return sb.String()
}

func TestBidiTest(t *testing.T) {
	f, err := os.Open(filepath.Join(kitDir(t), "suites/bidi/unicode/BidiTest.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var r Resolver
	var levels, order string
	cases, fails := 0, 0
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if strings.HasPrefix(line, "@Levels:") {
			levels = strings.TrimSpace(line[8:])
			continue
		}
		if strings.HasPrefix(line, "@Reorder:") {
			order = strings.TrimSpace(line[9:])
			continue
		}
		if line == "" || line[0] == '#' || line[0] == '@' {
			continue
		}
		in, bits, _ := strings.Cut(line, ";")
		var text []rune
		for _, c := range strings.Fields(in) {
			text = append(text, classRune[c])
		}
		b, _ := strconv.Atoi(strings.TrimSpace(bits))
		for k, dir := range []Direction{Auto, LTR, RTL} {
			if b&(1<<k) == 0 {
				continue
			}
			cases++
			r.Resolve(text, dir)
			ls := r.LineLevels(nil, 0, len(text))
			ord := r.VisualOrder(nil, 0, len(text))
			if g, w := fmtLevels(ls), levels; g != w || fmtOrder(ord) != order {
				fails++
				if fails <= 10 {
					t.Errorf("line %d %q dir %d: levels %q want %q; order %q want %q", lineNo, in, dir, g, w, fmtOrder(ord), order)
				}
			}
		}
	}
	t.Logf("BidiTest: %d cases, %d failures", cases, fails)
	if fails > 0 {
		t.Fail()
	}
}

func TestBidiCharacterTest(t *testing.T) {
	f, err := os.Open(filepath.Join(kitDir(t), "suites/bidi/unicode/BidiCharacterTest.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var r Resolver
	cases, fails := 0, 0
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		fs := strings.Split(line, ";")
		if len(fs) < 5 {
			continue
		}
		var text []rune
		for _, h := range strings.Fields(fs[0]) {
			v, _ := strconv.ParseUint(h, 16, 32)
			text = append(text, rune(v))
		}
		dir := [...]Direction{LTR, RTL, Auto}[fs[1][0]-'0']
		cases++
		r.Resolve(text, dir)
		ls := r.LineLevels(nil, 0, len(text))
		ord := r.VisualOrder(nil, 0, len(text))
		pl := fmt.Sprint(r.Paragraphs()[0].Level)
		if fmtLevels(ls) != strings.TrimSpace(fs[3]) || fmtOrder(ord) != strings.TrimSpace(fs[4]) || pl != strings.TrimSpace(fs[2]) {
			fails++
			if fails <= 10 {
				t.Errorf("line %d: para %s want %s; levels %q want %q; order %q want %q", lineNo, pl, fs[2], fmtLevels(ls), fs[3], fmtOrder(ord), fs[4])
			}
		}
	}
	t.Logf("BidiCharacterTest: %d cases, %d failures", cases, fails)
	if fails > 0 {
		t.Fail()
	}
}
