package otlayout

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// testFont is a minimal sfnt reader for tests: a table directory, a cmap
// lookup and horizontal advances.
type testFont struct {
	data   []byte
	tables map[string][]byte
	cmap   func(r rune) uint32
	nHM    int

	// A variable face at one design: normalised coordinates, advances and
	// contour points at that design (set by the shared-cases test through
	// InstanceProvider).
	coords []int16
	advFn  func(gid uint32) int32
	points ContourPointFunc
}

func parseTestFont(data []byte, face int) (*testFont, error) {
	base := 0
	if len(data) >= 12 && string(data[:4]) == "ttcf" {
		n := int(binary.BigEndian.Uint32(data[8:]))
		if face >= n {
			return nil, errors.New("face out of range")
		}
		base = int(binary.BigEndian.Uint32(data[12+4*face:]))
	}
	if base+12 > len(data) {
		return nil, errors.New("short")
	}
	n := int(binary.BigEndian.Uint16(data[base+4:]))
	f := &testFont{data: data, tables: map[string][]byte{}}
	for i := 0; i < n; i++ {
		r := data[base+12+16*i:]
		tag := string(r[:4])
		off := int(binary.BigEndian.Uint32(r[8:]))
		ln := int(binary.BigEndian.Uint32(r[12:]))
		if off+ln > len(data) {
			return nil, errors.New("table out of range")
		}
		f.tables[tag] = data[off : off+ln]
	}
	f.nHM = u16(f.tables["hhea"], 34)
	cm := f.tables["cmap"]
	var best []byte
	bestScore := -1
	for i := 0; i < u16(cm, 2); i++ {
		pid, eid := u16(cm, 4+8*i), u16(cm, 6+8*i)
		sub := sub(cm, u32(cm, 8+8*i))
		score := -1
		switch {
		case pid == 3 && eid == 10, pid == 0 && eid == 4:
			score = 3
		case pid == 3 && eid == 1:
			score = 2
		case pid == 0:
			score = 1
		}
		if score > bestScore && (u16(sub, 0) == 4 || u16(sub, 0) == 12) {
			best, bestScore = sub, score
		}
	}
	if best == nil {
		return nil, errors.New("no usable cmap")
	}
	f.cmap = func(r rune) uint32 { return cmapLookup(best, uint32(r)) }
	return f, nil
}

func cmapLookup(t []byte, c uint32) uint32 {
	switch u16(t, 0) {
	case 12:
		n := u32(t, 12)
		for i := 0; i < n; i++ {
			s, e, g := uint32(u32(t, 16+12*i)), uint32(u32(t, 20+12*i)), uint32(u32(t, 24+12*i))
			if c >= s && c <= e {
				return g + c - s
			}
		}
	case 4:
		if c > 0xFFFF {
			return 0
		}
		sc := u16(t, 6) / 2
		endO, startO, deltaO, rangeO := 14, 16+2*sc, 16+4*sc, 16+6*sc
		for i := 0; i < sc; i++ {
			if uint32(u16(t, endO+2*i)) >= c {
				if uint32(u16(t, startO+2*i)) > c {
					return 0
				}
				ro := u16(t, rangeO+2*i)
				if ro == 0 {
					return (c + uint32(u16(t, deltaO+2*i))) & 0xFFFF
				}
				g := uint32(u16(t, rangeO+2*i+ro+2*int(c-uint32(u16(t, startO+2*i)))))
				if g == 0 {
					return 0
				}
				return (g + uint32(u16(t, deltaO+2*i))) & 0xFFFF
			}
		}
	}
	return 0
}

func (f *testFont) advance(gid uint32) int32 {
	if f.advFn != nil {
		return f.advFn(gid)
	}
	hm := f.tables["hmtx"]
	if f.nHM == 0 {
		return 0
	}
	i := int(gid)
	if i >= f.nHM {
		i = f.nHM - 1
	}
	return int32(u16(hm, 4*i))
}

func (f *testFont) layout(name string, gpos bool) *Table {
	d, ok := f.tables[name]
	if !ok {
		return nil
	}
	t, err := ParseTable(d, gpos)
	if err != nil {
		return nil
	}
	return t
}

// dataFont loads a font from the shared test data named by ONEFONT_TEST_DATA, skipping
// the test when it is not set.
func dataFont(tb testing.TB, path string, face int) *testFont {
	tb.Helper()
	root := os.Getenv("ONEFONT_TEST_DATA")
	if root == "" {
		tb.Skip("ONEFONT_TEST_DATA not set")
	}
	data, err := os.ReadFile(filepath.Join(root, "fonts", path))
	if err != nil {
		tb.Fatal(err)
	}
	f, err := parseTestFont(data, face)
	if err != nil {
		tb.Fatal(err)
	}
	return f
}
