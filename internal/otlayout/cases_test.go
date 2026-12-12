package otlayout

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

type dataCase struct {
	ID        string `json:"id"`
	Operation struct {
		Text      json.RawMessage `json:"text"`
		Codepoint []int           `json:"codepoints"`
		Fonts     []struct {
			Path string `json:"path"`
			Face int    `json:"face"`
		} `json:"fonts"`
		Args struct {
			Direction  string             `json:"direction"`
			Script     string             `json:"script"`
			Language   *string            `json:"language"`
			Features   []string           `json:"features"`
			Variations map[string]float64 `json:"variations"`
		} `json:"args"`
	} `json:"operation"`
	Expect struct {
		Glyphs []struct {
			Gid     uint32 `json:"gid"`
			Cluster uint32 `json:"cluster"`
			Ax      int32  `json:"ax"`
			Ay      int32  `json:"ay"`
			Dx      int32  `json:"dx"`
			Dy      int32  `json:"dy"`
		} `json:"glyphs"`
	} `json:"expect"`
}

func (c *dataCase) text(dir string) ([]rune, error) {
	if c.Operation.Codepoint != nil {
		r := make([]rune, len(c.Operation.Codepoint))
		for i, v := range c.Operation.Codepoint {
			r[i] = rune(v)
		}
		return r, nil
	}
	var s string
	if json.Unmarshal(c.Operation.Text, &s) == nil && len(c.Operation.Text) > 0 && c.Operation.Text[0] == '"' {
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
	r := make([]rune, 0, len(data))
	for len(data) > 0 {
		c, n := utf8.DecodeRune(data)
		r = append(r, c)
		data = data[n:]
	}
	return r, nil
}

func glyphString(g []outGlyph) string {
	var sb strings.Builder
	for i, x := range g {
		if i > 0 {
			sb.WriteByte('|')
		}
		fmt.Fprintf(&sb, "%d=%d", x.gid, x.cluster)
		if x.dx != 0 || x.dy != 0 {
			fmt.Fprintf(&sb, "@%d,%d", x.dx, x.dy)
		}
		fmt.Fprintf(&sb, "+%d", x.ax)
		if x.ay != 0 {
			fmt.Fprintf(&sb, ",%d", x.ay)
		}
	}
	return sb.String()
}

// InstanceProvider turns a case's variations into what the test shaper needs
// of a variable face: normalised coordinates, advances and contour points at
// that design. The external test file cases_var_test.go sets it from the root
// package, which the engine's own package cannot import.
var InstanceProvider func(data []byte, face int, vars map[string]float64) (coords []int16, advance func(gid uint32) int32, points ContourPointFunc, err error)

// TestSharedShapeCases runs the shared shape cases for the default shaper's scripts
// (latin, cjk, hebrew and the variable fonts at their instances)
// through the engine and compares whole glyph runs with HarfBuzz's. It needs
// ONEFONT_TEST_DATA (a checkout of the shared test data) and ONEFONT_UCD (a directory with
// UnicodeData.txt and CompositionExclusions.txt, for the test shaper's
// normalisation).
func TestSharedShapeCases(t *testing.T) {
	root := os.Getenv("ONEFONT_TEST_DATA")
	if root == "" {
		t.Skip("ONEFONT_TEST_DATA not set")
	}
	u := loadUCD(t)
	var buf Buffer
	total := map[string][2]int{}
	var failed []string
	for _, group := range []string{"latin", "cjk", "hebrew", "variable", "variable-cff2"} {
		dirs, _ := filepath.Glob(filepath.Join(root, "suites", "shape", group, "*", "case.json"))
		sort.Strings(dirs)
		for _, cj := range dirs {
			data, err := os.ReadFile(cj)
			if err != nil {
				t.Fatal(err)
			}
			var c dataCase
			if err := json.Unmarshal(data, &c); err != nil {
				t.Fatal(err)
			}
			if len(c.Operation.Args.Variations) > 0 && InstanceProvider == nil {
				continue
			}
			tt := total[group]
			tt[1]++
			dir := filepath.Dir(cj)
			text, err := c.text(dir)
			if err != nil {
				t.Fatal(err)
			}
			f := dataFont(t, c.Operation.Fonts[0].Path, c.Operation.Fonts[0].Face)
			if len(c.Operation.Args.Variations) > 0 {
				var err error
				if f.coords, f.advFn, f.points, err = InstanceProvider(f.data, c.Operation.Fonts[0].Face, c.Operation.Args.Variations); err != nil {
					t.Fatalf("%s: %v", c.ID, err)
				}
			}
			var feats []Feature
			for _, s := range c.Operation.Args.Features {
				ft, err := ParseFeature(s)
				if err != nil {
					t.Fatal(err)
				}
				feats = append(feats, ft)
			}
			lang := ""
			if c.Operation.Args.Language != nil {
				lang = *c.Operation.Args.Language
			}
			got := shapeDefault(u, f, text, c.Operation.Args.Direction == "rtl", c.Operation.Args.Script, lang, feats, &buf)
			want := make([]outGlyph, len(c.Expect.Glyphs))
			for i, g := range c.Expect.Glyphs {
				want[i] = outGlyph{g.Gid, g.Cluster, g.Ax, g.Ay, g.Dx, g.Dy}
			}
			name := filepath.Base(dir)
			if glyphString(got) == glyphString(want) {
				tt[0]++
			} else {
				t.Errorf("%s/%s\n  got  %s\n  want %s", group, name, glyphString(got), glyphString(want))
				failed = append(failed, group+"/"+name)
			}
			total[group] = tt
		}
	}
	for g, v := range total {
		t.Logf("%s: %d/%d", g, v[0], v[1])
	}
	if p := os.Getenv("ONEFONT_TEST_FAILS"); p != "" {
		os.WriteFile(p, []byte(strings.Join(failed, "\n")+"\n"), 0o644)
	}
}
