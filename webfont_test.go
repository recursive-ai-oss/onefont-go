package onefont

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func readWebFontTestdata(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "webfont", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// sameFace fails the test when two faces differ in anything a user can read:
// glyph count, tables whose bytes a web font keeps exactly, outlines, metrics
// and the cmap of the Basic Multilingual Plane.
func sameFace(t *testing.T, name string, got, want *Face) {
	t.Helper()
	if got.NumGlyphs() != want.NumGlyphs() || got.UnitsPerEm() != want.UnitsPerEm() {
		t.Fatalf("%s: %d glyphs at %d upem, want %d at %d", name, got.NumGlyphs(), got.UnitsPerEm(), want.NumGlyphs(), want.UnitsPerEm())
	}
	if !reflect.DeepEqual(got.Tags(), want.Tags()) {
		t.Fatalf("%s: tables %v, want %v", name, got.Tags(), want.Tags())
	}
	for _, tag := range want.Tags() {
		// glyf, loca and hmtx may be encoded differently (same meaning), and
		// head carries a checksum adjustment of the whole file.
		switch tag {
		case TagGlyf, TagLoca, TagHmtx, TagHead:
			continue
		}
		if !bytes.Equal(got.Table(tag), want.Table(tag)) {
			t.Errorf("%s: table %v differs", name, tag)
		}
	}
	for g := range GlyphID(want.NumGlyphs()) {
		pg, errG := got.GlyphPath(g)
		pw, errW := want.GlyphPath(g)
		if (errG == nil) != (errW == nil) || !reflect.DeepEqual(pg, pw) {
			t.Fatalf("%s: glyph %d outline differs (%v, %v)", name, g, errG, errW)
		}
		ag, lg := got.HMetrics(g)
		aw, lw := want.HMetrics(g)
		if ag != aw || lg != lw {
			t.Fatalf("%s: glyph %d metrics %d,%d, want %d,%d", name, g, ag, lg, aw, lw)
		}
	}
	for r := rune(0); r < 0x10000; r++ {
		if got.GlyphIndex(r) != want.GlyphIndex(r) {
			t.Fatalf("%s: cmap differs at %U", name, r)
		}
	}
}

var webFontCases = []struct{ wrapped, plain string }{
	{"truetype.woff", "truetype.ttf"},
	{"truetype.woff2", "truetype.ttf"},
	{"truetype-untransformed.woff2", "truetype.ttf"},
	{"cff.woff", "cff.otf"},
	{"cff.woff2", "cff.otf"},
	{"cff2.woff", "cff2.otf"},
	{"cff2.woff2", "cff2.otf"},
	{"NotoSans-Subset-Regular.woff", "NotoSans-Subset-Regular.ttf"},
	{"NotoSans-Subset-Regular.woff2", "NotoSans-Subset-Regular.ttf"},
	{"NotoSans-Subset-Regular-untransformed.woff2", "NotoSans-Subset-Regular.ttf"},
	{"NotoSans-Subset-Regular-hmtx.woff2", "NotoSans-Subset-Regular.ttf"},
}

func TestUnwrapWebFontMatchesPlainFont(t *testing.T) {
	for _, c := range webFontCases {
		t.Run(c.wrapped, func(t *testing.T) {
			w := readWebFontTestdata(t, c.wrapped)
			if !IsWebFont(w) {
				t.Fatal("IsWebFont is false")
			}
			plain := readWebFontTestdata(t, c.plain)
			if IsWebFont(plain) {
				t.Fatal("IsWebFont is true for a plain font")
			}
			u, err := UnwrapWebFont(w)
			if err != nil {
				t.Fatal(err)
			}
			if IsWebFont(u) {
				t.Fatal("the result is still a web font")
			}
			got, err := Parse(u)
			if err != nil {
				t.Fatal(err)
			}
			want, err := Parse(plain)
			if err != nil {
				t.Fatal(err)
			}
			sameFace(t, c.wrapped, got, want)
			// Unwrapping is deterministic.
			u2, _ := UnwrapWebFont(w)
			if !bytes.Equal(u, u2) {
				t.Error("two unwraps differ")
			}
		})
	}
}

func TestUnwrapWebFontCollection(t *testing.T) {
	w := readWebFontTestdata(t, "collection.woff2")
	plain := readWebFontTestdata(t, "collection.ttc")
	u, err := UnwrapWebFont(w)
	if err != nil {
		t.Fatal(err)
	}
	n, err := NumFaces(u)
	wantN, _ := NumFaces(plain)
	if err != nil || n != wantN || n < 2 {
		t.Fatalf("NumFaces = %d, %v; want %d", n, err, wantN)
	}
	for i := range n {
		got, err := Parse(u, WithFace(i))
		if err != nil {
			t.Fatal(err)
		}
		want, _ := Parse(plain, WithFace(i))
		sameFace(t, "collection face", got, want)
	}
}

func TestUnwrapWebFontChecksums(t *testing.T) {
	// The unwrapped file is a well-formed sfnt: every table checksum in the
	// directory matches its data (head excepted, which holds the adjustment).
	u, err := UnwrapWebFont(readWebFontTestdata(t, "NotoSans-Subset-Regular.woff2"))
	if err != nil {
		t.Fatal(err)
	}
	n := int(binary.BigEndian.Uint16(u[4:]))
	for i := range n {
		e := 12 + 16*i
		tag := string(u[e : e+4])
		sum := binary.BigEndian.Uint32(u[e+4:])
		off, length := int(binary.BigEndian.Uint32(u[e+8:])), int(binary.BigEndian.Uint32(u[e+12:]))
		if tag == "head" {
			continue
		}
		var got uint32
		tab := append([]byte(nil), u[off:off+length]...)
		for len(tab)%4 != 0 {
			tab = append(tab, 0)
		}
		for j := 0; j < len(tab); j += 4 {
			got += binary.BigEndian.Uint32(tab[j:])
		}
		if got != sum {
			t.Errorf("table %s: checksum %08x, directory says %08x", tag, got, sum)
		}
	}
}

func TestUnwrapWebFontNotWebFont(t *testing.T) {
	for _, in := range [][]byte{nil, {1, 2, 3}, readWebFontTestdata(t, "truetype.ttf"), []byte("wOF")} {
		if IsWebFont(in) {
			t.Errorf("IsWebFont(%q) = true", in)
		}
		_, err := UnwrapWebFont(in)
		if !errors.Is(err, ErrUnsupportedFormat) {
			t.Errorf("UnwrapWebFont(%.4q) error = %v, want ErrUnsupportedFormat", in, err)
		}
	}
}

func TestUnwrapWebFontLimit(t *testing.T) {
	for _, name := range []string{"NotoSans-Subset-Regular.woff", "NotoSans-Subset-Regular.woff2", "collection.woff2"} {
		w := readWebFontTestdata(t, name)
		full, err := UnwrapWebFont(w)
		if err != nil {
			t.Fatal(err)
		}
		// Exactly the size fits; one byte less does not.
		if _, err := UnwrapWebFont(w, WithMaxFontSize(len(full))); err != nil {
			t.Errorf("%s: limit = size: %v", name, err)
		}
		if _, err := UnwrapWebFont(w, WithMaxFontSize(len(full)-1)); !errors.Is(err, ErrLimit) {
			t.Errorf("%s: limit below size: %v, want ErrLimit", name, err)
		}
		if _, err := UnwrapWebFont(w, WithMaxFontSize(10)); !errors.Is(err, ErrLimit) {
			t.Errorf("%s: tiny limit: %v, want ErrLimit", name, err)
		}
	}
	// A value below 1 means the default.
	w := readWebFontTestdata(t, "truetype.woff2")
	if _, err := UnwrapWebFont(w, WithMaxFontSize(0)); err != nil {
		t.Errorf("limit 0: %v", err)
	}
}

// totalAlloc reports the bytes the heap allocated while f ran.
func totalAlloc(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

func be32put(b []byte, off int, v uint32) { binary.BigEndian.PutUint32(b[off:], v) }

// woff1With builds a WOFF file of one table with the given directory values.
func woff1With(tag string, stored []byte, origLength uint32) []byte {
	b := make([]byte, 44+20, 64+len(stored))
	copy(b, "wOFF")
	be32put(b, 4, 0x00010000)
	binary.BigEndian.PutUint16(b[12:], 1)
	copy(b[44:], tag)
	be32put(b, 48, 64)
	be32put(b, 52, uint32(len(stored)))
	be32put(b, 56, origLength)
	b = append(b, stored...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	be32put(b, 8, uint32(len(b)))
	return b
}

func TestUnwrapWebFontBombs(t *testing.T) {
	// A WOFF table that promises 16 bytes but inflates to 32 MiB.
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	zw.Write(make([]byte, 32<<20))
	zw.Close()
	bomb := woff1With("DSIG", z.Bytes(), 16)
	// A table that promises 1 GiB: refused from the directory alone.
	big := woff1With("DSIG", z.Bytes(), 1<<30)
	// A WOFF2 whose directory promises 16 bytes and whose stream holds 8 MiB.
	bomb2 := readWebFontTestdata(t, "bomb.woff2")

	for name, in := range map[string][]byte{"woff inflates too far": bomb, "woff2 stream too long": bomb2} {
		var err error
		alloc := totalAlloc(func() { _, err = UnwrapWebFont(in) })
		if !errors.Is(err, ErrInvalidFont) {
			t.Errorf("%s: error = %v, want ErrInvalidFont", name, err)
		}
		if alloc > 4<<20 {
			t.Errorf("%s: allocated %d bytes", name, alloc)
		}
	}
	var err error
	alloc := totalAlloc(func() { _, err = UnwrapWebFont(big, WithMaxFontSize(1<<20)) })
	if !errors.Is(err, ErrLimit) || alloc > 1<<20 {
		t.Errorf("1 GiB promise: error = %v, allocated %d", err, alloc)
	}
}

func TestUnwrapWebFontTruncated(t *testing.T) {
	for _, name := range []string{"truetype.woff", "truetype.woff2", "collection.woff2", "cff2.woff2", "NotoSans-Subset-Regular.woff2", "NotoSans-Subset-Regular.woff"} {
		w := readWebFontTestdata(t, name)
		step := 1
		if len(w) > 4096 {
			step = 7
		}
		for n := 0; n < len(w); n += step {
			if _, err := UnwrapWebFont(w[:n]); err == nil {
				t.Fatalf("%s cut to %d of %d bytes unwrapped without error", name, n, len(w))
			}
		}
	}
}

func TestUnwrapWebFontCorrupted(t *testing.T) {
	// Flipping any byte gives a font or an error, never a panic, and the same
	// answer every time. Some flips must be caught.
	for _, name := range []string{"truetype.woff", "truetype.woff2", "collection.woff2", "cff.woff2", "truetype-untransformed.woff2"} {
		w := readWebFontTestdata(t, name)
		caught := 0
		for i := range w {
			for _, mask := range []byte{0x01, 0x80, 0xFF} {
				c := bytes.Clone(w)
				c[i] ^= mask
				u1, err1 := UnwrapWebFont(c, WithMaxFontSize(1<<20))
				u2, err2 := UnwrapWebFont(c, WithMaxFontSize(1<<20))
				if (err1 == nil) != (err2 == nil) || !bytes.Equal(u1, u2) {
					t.Fatalf("%s byte %d ^ %#x: results differ between runs", name, i, mask)
				}
				if err1 != nil {
					caught++
					if !errors.Is(err1, ErrInvalidFont) && !errors.Is(err1, ErrLimit) && !errors.Is(err1, ErrUnsupportedFormat) {
						t.Fatalf("%s byte %d: error %v wraps no package error", name, i, err1)
					}
				} else if len(u1) > 0 {
					// Whatever came out must parse or fail cleanly.
					Parse(u1)
				}
			}
		}
		if caught == 0 {
			t.Errorf("%s: no corruption was detected", name)
		}
	}
}

func TestParseSaysUnwrapFirst(t *testing.T) {
	_, err := Parse(readWebFontTestdata(t, "truetype.woff"))
	if !errors.Is(err, ErrUnsupportedFormat) {
		t.Fatalf("Parse(WOFF) error = %v", err)
	}
}
