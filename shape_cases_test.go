package onefont

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"
)

type dataShapeCase struct {
	ID        string `json:"id"`
	Operation struct {
		Text       json.RawMessage `json:"text"`
		Codepoints []int           `json:"codepoints"`
		Fonts      []struct {
			Path string `json:"path"`
			Face int    `json:"face"`
		} `json:"fonts"`
		Args struct {
			Direction string   `json:"direction"`
			Script    string   `json:"script"`
			Language  *string  `json:"language"`
			Features  []string `json:"features"`
			// ClusterLevel is "grapheme" in the cases that ask for WithGraphemeClusters.
			ClusterLevel string             `json:"cluster_level"`
			Variations   map[string]float64 `json:"variations"`
		} `json:"args"`
	} `json:"operation"`
	Expect struct {
		Glyphs []struct {
			Gid     int   `json:"gid"`
			Cluster int   `json:"cluster"`
			Ax      int32 `json:"ax"`
			Ay      int32 `json:"ay"`
			Dx      int32 `json:"dx"`
			Dy      int32 `json:"dy"`
		} `json:"glyphs"`
	} `json:"expect"`
}

func (c *dataShapeCase) runes(dir string) ([]rune, error) {
	if c.Operation.Codepoints != nil {
		r := make([]rune, len(c.Operation.Codepoints))
		for i, v := range c.Operation.Codepoints {
			r[i] = rune(v)
		}
		return r, nil
	}
	var s string
	if len(c.Operation.Text) > 0 && c.Operation.Text[0] == '"' {
		if err := json.Unmarshal(c.Operation.Text, &s); err != nil {
			return nil, err
		}
		return []rune(s), nil
	}
	var ref struct{ File string }
	if err := json.Unmarshal(c.Operation.Text, &ref); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, ref.File))
	if err != nil {
		return nil, err
	}
	return []rune(string(data)), nil
}

// TestSharedShapeCases runs the shared shape cases through Shape and compares whole
// glyph runs (IDs, clusters as code point indices, advances, offsets) with
// HarfBuzz's recorded output. ONEFONT_TEST_DATA names a checkout of the shared test data;
// ONEFONT_TEST_GROUPS (comma separated) narrows the groups. It fails on any
// miss in the groups latin, cjk, hebrew, arabic, mixed, variable,
// variable-cff2, the synthetic groups, balinese, javanese, khmer, myanmar, thai, lao and tibetan,
// and reports the others. ONEFONT_TEST_VERBOSE logs every miss.
func TestSharedShapeCases(t *testing.T) {
	root := os.Getenv("ONEFONT_TEST_DATA")
	if root == "" {
		t.Skip("ONEFONT_TEST_DATA not set")
	}
	// Groups whose shaper is written must match; the others are only reported.
	gate := map[string]bool{"latin": true, "cjk": true, "hebrew": true, "arabic": true, "mixed": true, "variable": true, "variable-cff2": true,
		"balinese": true, "javanese": true, "batak": true, "kharoshthi": true, "chakma": true, "cham": true, "grantha": true, "sundanese": true, "khmer": true, "myanmar": true, "thai": true, "lao": true, "tibetan": true,
		"arabic-tatweel": true, "marks-nogpos-latin": true, "marks-nogpos-latin-rtl": true, "marks-nogpos-nogdef": true, "marks-nogpos-hebrew": true, "marks-nogpos-arabic": true,
		"synthetic-cff2": true, "synthetic-cff2-fdselect4": true, "synthetic-glyf": true, "synthetic-glyf-nohvar": true}
	groups, _ := filepath.Glob(filepath.Join(root, "suites", "shape", "*"))
	want := map[string]bool{}
	if g := os.Getenv("ONEFONT_TEST_GROUPS"); g != "" {
		for _, n := range strings.Split(g, ",") {
			want[n] = true
		}
	}
	faces := map[string]*Face{}
	sh := NewShaper()
	var run Run
	for _, gdir := range groups {
		group := filepath.Base(gdir)
		if group == "robust" {
			// Hostile fonts and runs carry no expected glyphs; the shared data's robust
			// mode judges them through the adapter.
			continue
		}
		if len(want) > 0 && !want[group] {
			continue
		}
		cases, _ := filepath.Glob(filepath.Join(gdir, "*", "case.json"))
		sort.Strings(cases)
		pass, fail := 0, 0
		var failures []string
		for _, cj := range cases {
			data, err := os.ReadFile(cj)
			if err != nil {
				t.Fatal(err)
			}
			var c dataShapeCase
			if err := json.Unmarshal(data, &c); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Dir(cj)
			rs, err := c.runes(dir)
			if err != nil {
				t.Fatal(err)
			}
			fo := c.Operation.Fonts[0]
			key := fmt.Sprintf("%s#%d", fo.Path, fo.Face)
			face := faces[key]
			if face == nil {
				fd, err := os.ReadFile(filepath.Join(root, "fonts", fo.Path))
				if err != nil {
					t.Fatal(err)
				}
				if face, err = Parse(fd, WithFace(fo.Face)); err != nil {
					t.Fatal(err)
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
					t.Fatal(err)
				}
				font = inst
			}
			opts := []ShapeOption{WithScript(c.Operation.Args.Script)}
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
			ranged := false
			for _, fs := range c.Operation.Args.Features {
				if strings.Contains(fs, "[") {
					// Feature ranges count code points in the shared data; the
					// adapter test covers them, this one does not.
					ranged = true
					break
				}
				f, err := ParseFeature(fs)
				if err != nil {
					t.Fatal(err)
				}
				opts = append(opts, WithFeatures(f))
			}
			if ranged {
				continue
			}
			text := string(rs)
			byteToCP := map[int]int{}
			off := 0
			for i, r := range rs {
				byteToCP[off] = i
				off += utf8.RuneLen(r)
			}
			var got, wantG []string
			func() {
				defer func() {
					if p := recover(); p != nil {
						got = []string{fmt.Sprint("PANIC ", p)}
					}
				}()
				if err := sh.Shape(&run, text, font, opts...); err != nil {
					got = []string{err.Error()}
					return
				}
				for i := range run.Len() {
					g := run.At(i)
					s := fmt.Sprintf("%d=%d", g.Glyph, byteToCP[g.Cluster])
					if g.OffsetX != 0 || g.OffsetY != 0 {
						s += fmt.Sprintf("@%d,%d", g.OffsetX, g.OffsetY)
					}
					s += fmt.Sprintf("+%d", g.AdvanceX)
					if g.AdvanceY != 0 {
						s += fmt.Sprintf(",%d", g.AdvanceY)
					}
					got = append(got, s)
				}
			}()
			for _, g := range c.Expect.Glyphs {
				s := fmt.Sprintf("%d=%d", g.Gid, g.Cluster)
				if g.Dx != 0 || g.Dy != 0 {
					s += fmt.Sprintf("@%d,%d", g.Dx, g.Dy)
				}
				s += fmt.Sprintf("+%d", g.Ax)
				if g.Ay != 0 {
					s += fmt.Sprintf(",%d", g.Ay)
				}
				wantG = append(wantG, s)
			}
			if strings.Join(got, "|") == strings.Join(wantG, "|") {
				pass++
				continue
			}
			fail++
			failures = append(failures, fmt.Sprintf("%s\n  got  %s\n  want %s", filepath.Base(dir), strings.Join(got, "|"), strings.Join(wantG, "|")))
		}
		t.Logf("%s: %d/%d", group, pass, pass+fail)
		if os.Getenv("ONEFONT_TEST_VERBOSE") != "" {
			for _, f := range failures {
				t.Logf("MISS %s/%s", group, f)
			}
		}
		if fail > 0 && gate[group] {
			for _, f := range failures {
				t.Errorf("%s/%s", group, f)
			}
		}
	}
}
