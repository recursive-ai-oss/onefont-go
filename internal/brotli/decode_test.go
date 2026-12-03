package brotli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The vectors are streams of a reference encoder over many settings; see
// testdata/make_vectors.py. A stream must decode to data of the recorded
// length and SHA-256.
func TestDecodeVectors(t *testing.T) {
	list, err := os.ReadFile("testdata/vectors.txt")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(string(list)), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 {
			t.Fatalf("bad manifest line %q", line)
		}
		size, _ := strconv.Atoi(f[1])
		src, err := os.ReadFile(filepath.Join("testdata", f[0]+".br"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Decode(src, size)
		if err != nil {
			t.Errorf("%s: %v", f[0], err)
			continue
		}
		sum := sha256.Sum256(got)
		if len(got) != size || hex.EncodeToString(sum[:]) != f[2] {
			t.Errorf("%s: %d bytes, sha256 %x; want %d bytes, %s", f[0], len(got), sum, size, f[2])
		}
		// A limit one byte short must be refused, not truncated.
		if size > 0 {
			if _, err := Decode(src, size-1); !errors.Is(err, ErrTooLarge) {
				t.Errorf("%s: limit %d: %v, want ErrTooLarge", f[0], size-1, err)
			}
		}
		n++
	}
	if n < 10 {
		t.Errorf("only %d vectors", n)
	}
}

// Every proper prefix of a stream is an error or, when the prefix happens to
// be a whole stream, shorter data; it never panics.
func TestDecodeTruncated(t *testing.T) {
	for _, name := range []string{"text-q11", "random", "mixed", "signed"} {
		src, err := os.ReadFile(filepath.Join("testdata", name+".br"))
		if err != nil {
			t.Fatal(err)
		}
		for cut := 0; cut < len(src); cut += 1 + len(src)/300 {
			if _, err := Decode(src[:cut], 1<<20); err == nil && cut < len(src)-2 {
				t.Fatalf("%s cut at %d of %d: no error", name, cut, len(src))
			}
		}
	}
}

// Flipped bits give an error or some data within the limit, never a panic and
// never more than the limit.
func TestDecodeCorrupted(t *testing.T) {
	src, err := os.ReadFile("testdata/text-q11.br")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(src)*8; i += 7 {
		b := bytes.Clone(src)
		b[i/8] ^= 1 << (i % 8)
		out, err := Decode(b, 200000)
		if err == nil && len(out) > 200000 {
			t.Fatalf("flip %d: %d bytes over the limit", i, len(out))
		}
	}
}

func TestRFCExamples(t *testing.T) {
	// RFC 7932 section 11.1 style: an empty last meta-block, and an
	// uncompressed meta-block ("A") then the empty last one.
	got, err := Decode([]byte{0x06}, 10)
	if err != nil || len(got) != 0 {
		t.Errorf("empty stream: %q, %v", got, err)
	}
	// WBITS 16 (bit 0), ISLAST 0, MNIBBLES 4 (00), MLEN-1 = 0 (16 bits),
	// ISUNCOMPRESSED 1, pad, 'A', then ISLAST 1 ISLASTEMPTY 1.
	stream := []byte{0x00, 0x00, 0x10, 'A', 0x03}
	got, err = Decode(stream, 10)
	if err != nil || string(got) != "A" {
		t.Errorf("uncompressed meta-block: %q, %v", got, err)
	}
	if _, err := Decode(nil, 10); !errors.Is(err, ErrCorrupt) {
		t.Errorf("no input: %v", err)
	}
	// WBITS pattern 0010001 is invalid.
	if _, err := Decode([]byte{0x11}, 10); !errors.Is(err, ErrCorrupt) {
		t.Errorf("bad window: %v", err)
	}
}

func FuzzDecode(f *testing.F) {
	for _, name := range []string{"tiny", "signed", "repeat", "empty", "text-q5-w10"} {
		if b, err := os.ReadFile(filepath.Join("testdata", name+".br")); err == nil {
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, src []byte) {
		a, e1 := Decode(src, 1<<22)
		b, e2 := Decode(src, 1<<22)
		if (e1 == nil) != (e2 == nil) || !bytes.Equal(a, b) {
			t.Fatal("not deterministic")
		}
		if len(a) > 1<<22 {
			t.Fatal("over the limit")
		}
	})
}
