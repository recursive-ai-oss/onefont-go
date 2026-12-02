// Package bidi implements the Unicode Bidirectional Algorithm (UAX #9) for
// Unicode 17.0.0.
//
// A Resolver works on one text at a time and keeps its scratch buffers
// between calls, so resolving many texts allocates only while the buffers
// grow. Nothing in it recurses on the input: embeddings and isolates use a
// fixed stack of the algorithm's maximum depth, and bracket pairing uses the
// algorithm's fixed bracket stack.
package bidi

import "recursiveai.org/go/onefont/internal/ucd"

// Level is an embedding level. Levels run from 0 to MaxDepth+1.
type Level uint8

// Removed is the level of a character that rule X9 removes (explicit
// embedding and override controls, and boundary neutrals). Such a character
// has no level, and does not take part in reordering.
const Removed Level = 0xFF

// MaxDepth is the deepest explicit embedding level (BD2).
const MaxDepth = 125

// MaxText is the most runes of a text that are processed; scratch indices
// are 32-bit.
const MaxText = 1<<31 - 8

// maxBracketDepth is the size of the bracket stack of BD16.
const maxBracketDepth = 63

// Direction is the base direction of the paragraphs of a text.
type Direction uint8

// Directions.
const (
	// Auto takes each paragraph's level from its first strong character
	// (rules P2 and P3), left to right when it has none.
	Auto Direction = iota
	// LTR makes every paragraph level 0.
	LTR
	// RTL makes every paragraph level 1.
	RTL
)

// Paragraph is the rune range of one paragraph and its level. A paragraph
// ends after a paragraph separator (class B), which belongs to it.
type Paragraph struct {
	Start, End int
	Level      Level
}

type class = ucd.BidiClass

// Resolver resolves the bidirectional levels of a text. The zero value is
// ready to use. A Resolver is not safe for concurrent use.
type Resolver struct {
	text   []rune
	orig   []class // Bidi_Class of every rune
	cls    []class // working classes, changed by the rules
	levels []Level // resolved levels before rule L1; Removed for X9
	paras  []Paragraph

	// Scratch for one paragraph.
	match   []int32 // matching PDI or initiator (BD9), -1 if none
	stack   []int32
	pos     []int32 // paragraph indices of the characters that survive X9
	posOf   []int32 // inverse of pos, -1 for removed characters
	runs    []run
	runAtK  []int32 // run starting at pos index k, or -1
	seq     []int32 // paragraph indices of the current isolating run sequence
	seqCls  []class
	seqOrig []class
	pairs   []bracketPair
	opens   [maxBracketDepth]openBracket
	res     []Level // resolved levels, written once the paragraph is done
	contBuf []bool
	lineBuf []Level
	lvBuf   []Level
}

type run struct{ k0, k1 int32 } // [k0,k1) in pos
type bracketPair struct{ open, close int32 }
type openBracket struct {
	pair rune
	at   int32
}

// Resolve runs the algorithm over text, replacing any previous result. The
// Resolver keeps a reference to text, which must not change until the next
// Resolve call. An empty text has no paragraphs.
func (r *Resolver) Resolve(text []rune, dir Direction) {
	text = text[:min(len(text), MaxText)]
	r.text = text
	n := len(text)
	r.orig = grow(r.orig, n)
	r.cls = grow(r.cls, n)
	r.levels = grow(r.levels, n)
	r.paras = r.paras[:0]
	for i, c := range text {
		r.orig[i] = ucd.BidiClassOf(c)
	}
	start := 0
	for i := 0; i < n; i++ {
		if r.orig[i] == ucd.BC_B || i == n-1 {
			r.paragraph(start, i+1, dir)
			start = i + 1
		}
	}
}

// Text returns the text of the last Resolve call.
func (r *Resolver) Text() []rune { return r.text }

// Paragraphs returns the paragraphs of the text. The result is valid until
// the next Resolve call.
func (r *Resolver) Paragraphs() []Paragraph { return r.paras }

// ResolvedLevels returns the level of every rune before rule L1, which
// depends on line boundaries. Removed marks characters removed by rule X9.
// The result is valid until the next Resolve call.
func (r *Resolver) ResolvedLevels() []Level { return r.levels[:len(r.text)] }

// Class returns the original Bidi_Class of the rune at index i.
func (r *Resolver) Class(i int) ucd.BidiClass { return r.orig[i] }

func grow[T any](s []T, n int) []T {
	if cap(s) < n {
		return make([]T, n, n+n/4)
	}
	return s[:n]
}

// paragraph resolves the paragraph text[s:e].
func (r *Resolver) paragraph(s, e int, dir Direction) {
	copy(r.cls[s:e], r.orig[s:e])
	r.matchIsolates(s, e)
	var base Level
	switch dir {
	case LTR:
	case RTL:
		base = 1
	default:
		base = r.firstStrong(s, s, e)
	}
	r.paras = append(r.paras, Paragraph{s, e, base})
	r.explicit(s, e, base)
	r.sequences(s, e, base)
}

// matchIsolates pairs isolate initiators with PDIs (BD9) in text[s:e].
func (r *Resolver) matchIsolates(s, e int) {
	r.match = grow(r.match, e-s)
	for i := range r.match {
		r.match[i] = -1
	}
	r.stack = r.stack[:0]
	for i := s; i < e; i++ {
		switch r.orig[i] {
		case ucd.BC_LRI, ucd.BC_RLI, ucd.BC_FSI:
			r.stack = append(r.stack, int32(i))
		case ucd.BC_PDI:
			if k := len(r.stack); k > 0 {
				o := int(r.stack[k-1])
				r.stack = r.stack[:k-1]
				r.match[o-s] = int32(i)
				r.match[i-s] = int32(o)
			}
		}
	}
}

// matchOf returns the matching PDI of the initiator at i (or the matching
// initiator of the PDI at i), or -1. The paragraph starts at s.
func (r *Resolver) matchOf(s, i int) int { return int(r.match[i-s]) }

// firstStrong applies rules P2 and P3 to text[s:e]: the level of the first
// strong character, skipping isolates, or 0 when there is none.
func (r *Resolver) firstStrong(ps, s, e int) Level {
	for i := s; i < e; i++ {
		switch r.orig[i] {
		case ucd.BC_L:
			return 0
		case ucd.BC_R, ucd.BC_AL:
			return 1
		case ucd.BC_LRI, ucd.BC_RLI, ucd.BC_FSI:
			// Characters up to the matching PDI are ignored; with no
			// matching PDI, up to the end of the paragraph.
			m := r.matchOf(ps, i)
			if m < 0 || m >= e {
				return 0
			}
			i = m
		}
	}
	return 0
}

type status struct {
	level    Level
	override class // BC_L, BC_R, or BC_ON for neutral
	isolate  bool
}

func isRemoved(c class) bool {
	switch c {
	case ucd.BC_RLE, ucd.BC_LRE, ucd.BC_RLO, ucd.BC_LRO, ucd.BC_PDF, ucd.BC_BN:
		return true
	}
	return false
}

func isInitiator(c class) bool { return c == ucd.BC_LRI || c == ucd.BC_RLI || c == ucd.BC_FSI }

// explicit applies rules X1 to X9: explicit levels, isolates and overrides.
func (r *Resolver) explicit(s, e int, base Level) {
	var stack [MaxDepth + 2]status
	sp := 0
	stack[0] = status{level: base, override: ucd.BC_ON}
	overflowIsolates, overflowEmbeddings, validIsolates := 0, 0, 0

	for i := s; i < e; i++ {
		c := r.orig[i]
		top := &stack[sp]
		switch c {
		case ucd.BC_RLE, ucd.BC_LRE, ucd.BC_RLO, ucd.BC_LRO:
			// X2 to X5.
			r.levels[i] = Removed
			var nl Level
			if c == ucd.BC_RLE || c == ucd.BC_RLO {
				nl = (top.level + 1) | 1
			} else {
				nl = (top.level + 2) &^ 1
			}
			if nl <= MaxDepth && overflowIsolates == 0 && overflowEmbeddings == 0 {
				var ov class = ucd.BC_ON
				if c == ucd.BC_RLO {
					ov = ucd.BC_R
				} else if c == ucd.BC_LRO {
					ov = ucd.BC_L
				}
				sp++
				stack[sp] = status{level: nl, override: ov}
			} else if overflowIsolates == 0 {
				overflowEmbeddings++
			}
		case ucd.BC_RLI, ucd.BC_LRI, ucd.BC_FSI:
			// X5a to X5c.
			r.levels[i] = top.level
			if top.override != ucd.BC_ON {
				r.cls[i] = top.override
			}
			rtl := c == ucd.BC_RLI
			if c == ucd.BC_FSI {
				end := e
				if m := r.matchOf(s, i); m >= 0 {
					end = m
				}
				rtl = r.firstStrong(s, i+1, end) == 1
			}
			var nl Level
			if rtl {
				nl = (top.level + 1) | 1
			} else {
				nl = (top.level + 2) &^ 1
			}
			if nl <= MaxDepth && overflowIsolates == 0 && overflowEmbeddings == 0 {
				validIsolates++
				sp++
				stack[sp] = status{level: nl, override: ucd.BC_ON, isolate: true}
			} else {
				overflowIsolates++
			}
		case ucd.BC_PDI:
			// X6a.
			if overflowIsolates > 0 {
				overflowIsolates--
			} else if validIsolates > 0 {
				overflowEmbeddings = 0
				for !stack[sp].isolate {
					sp--
				}
				sp--
				validIsolates--
			}
			top = &stack[sp]
			r.levels[i] = top.level
			if top.override != ucd.BC_ON {
				r.cls[i] = top.override
			}
		case ucd.BC_PDF:
			// X7.
			r.levels[i] = Removed
			if overflowIsolates == 0 {
				if overflowEmbeddings > 0 {
					overflowEmbeddings--
				} else if !top.isolate && sp > 0 {
					sp--
				}
			}
		case ucd.BC_B:
			// X8.
			r.levels[i] = base
		case ucd.BC_BN:
			r.levels[i] = Removed
		default:
			// X6.
			r.levels[i] = top.level
			if top.override != ucd.BC_ON {
				r.cls[i] = top.override
			}
		}
	}
}

// sequences builds the isolating run sequences of text[s:e] (X10) and
// resolves each.
func (r *Resolver) sequences(s, e int, base Level) {
	// Characters that survive rule X9, and the level runs among them.
	r.pos = r.pos[:0]
	r.posOf = grow(r.posOf, e-s)
	for i := s; i < e; i++ {
		if r.levels[i] == Removed {
			r.posOf[i-s] = -1
			continue
		}
		r.posOf[i-s] = int32(len(r.pos))
		r.pos = append(r.pos, int32(i))
	}
	np := len(r.pos)
	if np == 0 {
		return
	}
	r.res = grow(r.res, e-s)
	r.runs = r.runs[:0]
	r.runAtK = grow(r.runAtK, np)
	for k := range r.runAtK {
		r.runAtK[k] = -1
	}
	k0 := 0
	for k := 1; k <= np; k++ {
		if k == np || r.levels[r.pos[k]] != r.levels[r.pos[k0]] {
			r.runAtK[k0] = int32(len(r.runs))
			r.runs = append(r.runs, run{int32(k0), int32(k)})
			k0 = k
		}
	}

	// cont marks runs already placed behind an isolate initiator.
	cont := r.contFlags(len(r.runs))
	for ri := range r.runs {
		if cont[ri] {
			continue
		}
		r.seq = r.seq[:0]
		cur := ri
		for {
			rn := r.runs[cur]
			for k := rn.k0; k < rn.k1; k++ {
				r.seq = append(r.seq, r.pos[k])
			}
			last := int(r.pos[rn.k1-1])
			if !isInitiator(r.orig[last]) {
				break
			}
			m := r.matchOf(s, last)
			if m < 0 {
				break
			}
			mk := r.posOf[m-s]
			next := int32(-1)
			if mk >= 0 {
				next = r.runAtK[mk]
			}
			if next < 0 {
				break
			}
			cont[next] = true
			cur = int(next)
		}
		first := r.runs[ri]
		lastRun := r.runs[cur]
		// sos and eos (X10).
		lvl := r.levels[r.pos[first.k0]]
		prev := base
		if first.k0 > 0 {
			prev = r.levels[r.pos[first.k0-1]]
		}
		next := base
		lastChar := int(r.pos[lastRun.k1-1])
		if !isInitiator(r.orig[lastChar]) && int(lastRun.k1) < np {
			next = r.levels[r.pos[lastRun.k1]]
		}
		r.resolveSequence(s, lvl, dirOf(max(lvl, prev)), dirOf(max(lvl, next)))
	}
	for _, p := range r.pos {
		r.levels[p] = r.res[int(p)-s]
	}
}

// contFlags returns a cleared flag slice of length n, reusing storage.
func (r *Resolver) contFlags(n int) []bool {
	if cap(r.contBuf) < n {
		r.contBuf = make([]bool, n)
	}
	r.contBuf = r.contBuf[:n]
	for i := range r.contBuf {
		r.contBuf[i] = false
	}
	return r.contBuf
}

func dirOf(l Level) class {
	if l&1 == 1 {
		return ucd.BC_R
	}
	return ucd.BC_L
}
