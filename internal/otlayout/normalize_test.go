package otlayout

import (
	"bufio"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode"
)

// A small canonical normaliser for the test shaper, built from UnicodeData
// (named by ONEFONT_UCD). It follows what a default shaper does: decompose a
// character only when the font lacks a glyph for it, put the marks of a
// cluster in canonical order, and compose again where the font has the
// composed glyph.

type ucdData struct {
	ccc     map[rune]uint8
	decomp  map[rune][]rune
	compose map[[2]rune]rune
	// hebrew holds the Hebrew presentation forms that normalisation excludes.
	hebrew map[[2]rune]rune
}

var (
	ucdOnce sync.Once
	ucd     *ucdData
)

func loadUCD(tb testing.TB) *ucdData {
	tb.Helper()
	dir := os.Getenv("ONEFONT_UCD")
	if dir == "" {
		tb.Skip("ONEFONT_UCD not set")
	}
	ucdOnce.Do(func() {
		d := &ucdData{ccc: map[rune]uint8{}, decomp: map[rune][]rune{}, compose: map[[2]rune]rune{}, hebrew: map[[2]rune]rune{}}
		excl := map[rune]bool{}
		if f, err := os.Open(filepath.Join(dir, "CompositionExclusions.txt")); err == nil {
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				l, _, _ := strings.Cut(sc.Text(), "#")
				if l = strings.TrimSpace(l); l != "" {
					v, _ := strconv.ParseUint(l, 16, 32)
					excl[rune(v)] = true
				}
			}
			f.Close()
		}
		f, err := os.Open(filepath.Join(dir, "UnicodeData.txt"))
		if err != nil {
			tb.Fatal(err)
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			p := strings.Split(sc.Text(), ";")
			if len(p) < 6 {
				continue
			}
			cp, _ := strconv.ParseUint(p[0], 16, 32)
			if c, _ := strconv.Atoi(p[3]); c != 0 {
				d.ccc[rune(cp)] = uint8(c)
			}
			if p[5] != "" && p[5][0] != '<' {
				var rs []rune
				for _, h := range strings.Fields(p[5]) {
					v, _ := strconv.ParseUint(h, 16, 32)
					rs = append(rs, rune(v))
				}
				d.decomp[rune(cp)] = rs
			}
		}
		for c, rs := range d.decomp {
			if c >= 0xFB1D && c <= 0xFB4E && len(rs) == 2 {
				d.hebrew[[2]rune{rs[0], rs[1]}] = c
			}
			if len(rs) == 2 && !excl[c] && d.ccc[c] == 0 && d.ccc[rs[0]] == 0 {
				d.compose[[2]rune{rs[0], rs[1]}] = c
			}
		}
		ucd = d
	})
	return ucd
}

type normChar struct {
	r       rune
	cluster uint32
}

func isMark(r rune) bool { return unicode.In(r, unicode.Mn, unicode.Me, unicode.Mc) }

// normalize decomposes, reorders and recomposes text for font f.
func normalize(u *ucdData, f *testFont, in []normChar, hebrewForms bool) []normChar {
	var out []normChar
	for i := 0; i < len(in); {
		j := i + 1
		for j < len(in) && isMark(in[j].r) {
			j++
		}
		var grp []normChar
		for _, c := range in[i:j] {
			grp = u.decompose(f, grp, c)
		}
		// Canonical ordering of non-starters, stable.
		for a := 0; a < len(grp); {
			if u.ccc[grp[a].r] == 0 {
				a++
				continue
			}
			b := a
			for b < len(grp) && u.ccc[grp[b].r] != 0 {
				b++
			}
			run := grp[a:b]
			sort.SliceStable(run, func(x, y int) bool { return markOrder(u.ccc[run[x].r]) < markOrder(u.ccc[run[y].r]) })
			a = b
		}
		// Compose the starter with following marks where the font allows.
		if len(grp) > 1 {
			res := []normChar{grp[0]}
			lastCC := uint8(0)
			for _, m := range grp[1:] {
				cc := u.ccc[m.r]
				c, ok := u.compose[[2]rune{res[0].r, m.r}]
				if !ok && hebrewForms {
					c, ok = u.hebrew[[2]rune{res[0].r, m.r}]
				}
				if ok && f.cmap(c) != 0 && (len(res) == 1 || lastCC < cc) {
					res[0].r = c
					continue
				}
				res = append(res, m)
				lastCC = cc
			}
			grp = res
		}
		out = append(out, grp...)
		i = j
	}
	return out
}

func (u *ucdData) decompose(f *testFont, dst []normChar, c normChar) []normChar {
	if f.cmap(c.r) != 0 {
		return append(dst, c)
	}
	if d, ok := u.decomp[c.r]; ok {
		for _, r := range d {
			dst = u.decompose(f, dst, normChar{r, c.cluster})
		}
		return dst
	}
	return append(dst, c)
}

// markOrder maps a combining class to its sort key. The Hebrew points
// (classes 10 to 26) are ordered as the Hebrew script specification wants
// them, which is not the numeric order of their Unicode classes.
func markOrder(cc uint8) int {
	if cc >= 10 && cc <= 26 {
		return int(hebrewOrder[cc-10])
	}
	return int(cc)
}

var hebrewOrder = [17]uint8{22, 15, 16, 17, 23, 18, 19, 20, 21, 14, 24, 12, 25, 13, 10, 11, 26}
