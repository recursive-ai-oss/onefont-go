// Command dictgen generates the word-list tables in internal/dict/data, the
// dictionaries that line breaking uses for scripts written without spaces
// (Thai, Lao, Khmer and Burmese).
//
// It reads one pinned word list per script, checking each against a recorded
// SHA-256, and writes each as a minimal acyclic automaton in the packed form
// internal/dict reads. Lists are fetched into a cache directory the first
// time they are needed. The sources, their licences and versions are recorded
// in THIRD-PARTY-NOTICES.md at the repository root.
//
// Usage, from the tools directory:
//
//	go run ./dictgen          # write ../internal/dict/data/*.bin
//	go run ./dictgen -check   # regenerate in memory and compare with the checked-in files
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// source is one pinned word list.
type source struct {
	script string // output file name: data/<script>.bin
	url    string
	sha256 string
	// keep reports whether a code point may occur in a word; a word with
	// any other code point (Latin letters, punctuation, digits) is dropped.
	keep func(rune) bool
}

const icu = "https://raw.githubusercontent.com/unicode-org/icu/"

var sources = []source{
	{"thai", icu + "929cf40ecbf464bb133113995185c7353f2e106d/icu4c/source/data/brkitr/dictionaries/thaidict.txt",
		"3166abde40c0f44ab91c28f5ce96d7d1472cb7882e1c0bda0a72f8f69dba4274", inRange(0x0E01, 0x0E3A, 0x0E40, 0x0E4E)},
	{"lao", icu + "571d12abfbe73a974fbe9d260b85975cbfd5f43c/icu4c/source/data/brkitr/dictionaries/laodict.txt",
		"3c876934a3fa81031d2333525eafaca6a7c9f842e3b98f18c38880420afb5d36", inRange(0x0E81, 0x0EDF)},
	{"khmer", icu + "61607c27732906d36c5bd4d23ecc092f89f53a2b/icu4c/source/data/brkitr/dictionaries/khmerdict.txt",
		"87bee2d17cd5148aa36957eb05409eefc124de8ad519b81b789298ef3e60b5d9", inRange(0x1780, 0x17D3, 0x17DD, 0x17DD)},
	{"burmese", icu + "61607c27732906d36c5bd4d23ecc092f89f53a2b/icu4c/source/data/brkitr/dictionaries/burmesedict.txt",
		"61d8abc3d9102b2f9bf0c9f44db0d7ab89b18172d8cd26832e4c83174bd8673b", inRange(0x1000, 0x1049, 0x1050, 0x109D)},
}

// inRange returns a predicate for the union of the inclusive code point
// ranges lo0..hi0, lo1..hi1 and so on.
func inRange(b ...rune) func(rune) bool {
	return func(r rune) bool {
		for i := 0; i+1 < len(b); i += 2 {
			if r >= b[i] && r <= b[i+1] {
				return true
			}
		}
		return false
	}
}

func main() {
	cache := flag.String("cache", filepath.Join(os.TempDir(), "onefont-dict"), "directory holding the downloaded word lists")
	out := flag.String("out", "../internal/dict/data", "directory of the generated files")
	check := flag.Bool("check", false, "regenerate in memory and compare with the files in -out instead of writing them")
	flag.Parse()
	bad := false
	for _, s := range sources {
		got, err := Generate(*cache, s)
		if err != nil {
			fmt.Fprintln(os.Stderr, "dictgen:", s.script+":", err)
			os.Exit(1)
		}
		path := filepath.Join(*out, s.script+".bin")
		if *check {
			have, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(have, got) {
				fmt.Fprintf(os.Stderr, "dictgen: %s is out of date\n", path)
				bad = true
			}
			continue
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "dictgen:", err)
			os.Exit(1)
		}
		fmt.Printf("%s: %d bytes\n", path, len(got))
	}
	if bad {
		os.Exit(1)
	}
	if *check {
		fmt.Println("dictgen: generated files match")
	}
}

// Generate returns the table file for one source.
func Generate(cache string, s source) ([]byte, error) {
	raw, err := fetch(cache, s)
	if err != nil {
		return nil, err
	}
	words := parseWords(raw, s.keep)
	return encode(words)
}

// fetch returns the source file's bytes, from the cache or the network, and
// verifies its SHA-256.
func fetch(cache string, s source) ([]byte, error) {
	name := filepath.Join(cache, s.sha256+".txt")
	data, err := os.ReadFile(name)
	if err != nil {
		resp, err := http.Get(s.url)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", s.url, resp.Status)
		}
		if data, err = io.ReadAll(resp.Body); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(cache, 0o755); err == nil {
			_ = os.WriteFile(name, data, 0o644)
		}
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != s.sha256 {
		_ = os.Remove(name)
		return nil, fmt.Errorf("%s: SHA-256 %s, want %s", s.url, got, s.sha256)
	}
	return data, nil
}

// parseWords reads one word per line. Blank lines and lines that start
// (after white space) with '#' are comments. A word ends at the first white
// space. Words with a code point outside keep are dropped. The result is
// sorted and free of duplicates.
func parseWords(raw []byte, keep func(rune) bool) [][]rune {
	raw = bytes.TrimPrefix(raw, []byte("\xEF\xBB\xBF"))
	seen := map[string]bool{}
	var words [][]rune
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		if i := strings.IndexAny(line, " \t#"); i >= 0 {
			line = line[:i]
		}
		if !utf8.ValidString(line) || seen[line] {
			continue
		}
		w := []rune(line)
		ok := len(w) > 0
		for _, r := range w {
			if !keep(r) {
				ok = false
				break
			}
		}
		if ok {
			seen[line] = true
			words = append(words, w)
		}
	}
	sort.Slice(words, func(i, j int) bool { return less(words[i], words[j]) })
	return words
}

func less(a, b []rune) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

// ---- automaton ----

// node is a trie node; after minimisation, equal nodes are one.
type node struct {
	final bool
	syms  []int   // alphabet indices of the outgoing edges, ascending
	kids  []*node // targets, parallel to syms
	id    int     // identity after minimisation
	off   int     // edge index of this node's first edge
}

// Table file layout, little-endian:
//
//	uint32 alphabet size n (at most 511)
//	n × uint32 the alphabet's code points, ascending
//	edges, uint32 each, to the end of the file; the root's edges are first
//
// An edge: bits 0-8 the alphabet index of its character, bit 9 set when a
// word ends after it, bit 10 set on the last edge of its node, bits 11-31 the
// edge index of the target node's first edge (0 when the target has no edges,
// since the root is the only node at 0 and is never a target).
const (
	edgeFinal = 1 << 9
	edgeLast  = 1 << 10
	maxSym    = 511
	maxTarget = 1<<21 - 1
)

func encode(words [][]rune) ([]byte, error) {
	var alpha []rune
	index := map[rune]int{}
	{
		set := map[rune]bool{}
		for _, w := range words {
			for _, r := range w {
				set[r] = true
			}
		}
		for r := range set {
			alpha = append(alpha, r)
		}
		sort.Slice(alpha, func(i, j int) bool { return alpha[i] < alpha[j] })
		for i, r := range alpha {
			index[r] = i
		}
	}
	if len(alpha) > maxSym {
		return nil, fmt.Errorf("alphabet of %d code points does not fit", len(alpha))
	}

	root := &node{}
	for _, w := range words {
		n := root
		for _, r := range w {
			s := index[r]
			if k := len(n.syms); k > 0 && n.syms[k-1] == s {
				n = n.kids[k-1]
				continue
			}
			c := &node{}
			n.syms = append(n.syms, s)
			n.kids = append(n.kids, c)
			n = c
		}
		n.final = true
	}

	// Minimise bottom-up: nodes with the same finality and the same edges
	// are merged. Depth is the longest word, so recursion is bounded by
	// trusted input.
	canon := map[string]*node{}
	var min func(n *node) *node
	min = func(n *node) *node {
		var key strings.Builder
		if n.final {
			key.WriteByte(1)
		} else {
			key.WriteByte(0)
		}
		for i, k := range n.kids {
			n.kids[i] = min(k)
			fmt.Fprintf(&key, ",%d:%p", n.syms[i], n.kids[i])
		}
		if c, ok := canon[key.String()]; ok {
			return c
		}
		canon[key.String()] = n
		return n
	}
	root = min(root)

	// Lay out: the root first, then every other node with edges, each once
	// and in discovery order, so output is deterministic.
	var order []*node
	seen := map[*node]bool{root: true}
	queue := []*node{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		order = append(order, n)
		for _, k := range n.kids {
			if !seen[k] && len(k.kids) > 0 {
				seen[k] = true
				queue = append(queue, k)
			}
		}
	}
	total := 0
	for _, n := range order {
		n.off = total
		total += len(n.kids)
	}
	if total > maxTarget {
		return nil, fmt.Errorf("%d edges do not fit", total)
	}

	out := make([]byte, 0, 4+4*len(alpha)+4*total)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(alpha)))
	for _, r := range alpha {
		out = binary.LittleEndian.AppendUint32(out, uint32(r))
	}
	for _, n := range order {
		for i, k := range n.kids {
			e := uint32(n.syms[i])
			if k.final {
				e |= edgeFinal
			}
			if i == len(n.kids)-1 {
				e |= edgeLast
			}
			if len(k.kids) > 0 {
				e |= uint32(k.off) << 11
			}
			out = binary.LittleEndian.AppendUint32(out, e)
		}
	}
	return out, nil
}
