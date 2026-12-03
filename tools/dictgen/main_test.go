package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The checked-in tables are what the generator produces from the pinned
// word lists. The lists are fetched on first use into the directory named by
// ONEFONT_DICT_CACHE (default: a temporary one); without a network the test
// is skipped.
func TestTablesMatchGenerator(t *testing.T) {
	cache := os.Getenv("ONEFONT_DICT_CACHE")
	if cache == "" {
		cache = filepath.Join(t.TempDir(), "cache")
	}
	for _, s := range sources {
		got, err := Generate(cache, s)
		if err != nil {
			t.Skipf("%s: %v", s.script, err)
		}
		want, err := os.ReadFile(filepath.Join("..", "..", "internal", "dict", "data", s.script+".bin"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s: the checked-in table differs from a fresh run (go run ./dictgen)", s.script)
		}
	}
}

func TestParseWords(t *testing.T) {
	raw := []byte("\xEF\xBB\xBF # comment\nขก\nขก\n  ก\tvalue\nabc\nกx\n#ก\n\nก.ก\n")
	words := parseWords(raw, inRange(0x0E01, 0x0E3A))
	if len(words) != 2 || string(words[0]) != "ก" || string(words[1]) != "ขก" {
		t.Fatalf("got %q", words)
	}
}

func TestEncodeSmall(t *testing.T) {
	words := parseWords([]byte("กา\nขา\n"), inRange(0x0E01, 0x0E3A))
	got, err := encode(words)
	if err != nil {
		t.Fatal(err)
	}
	// Alphabet: ก ข า. The root has the edges ก and ข, which share one node below it with the edge า.
	// "กา" and "ขา" end in the same node, so the table has one node below the root.
	if n := (len(got) - 4 - 4*3) / 4; n != 3 {
		t.Errorf("want 3 edges, got %d", n)
	}
}
