package shapeprep

import "sync"

// The cluster grammars are small regular expressions over one byte per
// character. They run on a Thompson NFA simulation of their own rather than
// on package regexp: the simulation takes the longest match with no
// allocation per match, which keeps a warmed-up shaping call allocation
// free. It is linear in the text it looks at.
//
// The syntax is the part of regular expressions the grammars use: a byte, a
// class [abc], a group (?:...) or (...), alternation |, and the repeaters
// ?, * and +.

type nfaOp uint8

const (
	nfaSet   nfaOp = iota // consume a byte that is in set
	nfaSplit              // continue at x and at y
	nfaJmp                // continue at x
	nfaMatch
)

type nfaInst struct {
	op   nfaOp
	x, y int32
	set  [4]uint64
}

type nfaProg []nfaInst

// nfaScratch is the working memory of one simulation.
type nfaScratch struct {
	cur, next []int32
	seen      []uint32 // generation in which a state was last added
	gen       uint32
	stack     []int32
}

var nfaPool = sync.Pool{New: func() any { return new(nfaScratch) }}

// parser state for compileNFA.
type nfaParser struct {
	src  string
	pos  int
	prog nfaProg
}

// compileNFA compiles pattern. It panics on a malformed pattern: patterns
// are constants of this package.
func compileNFA(pattern string) nfaProg {
	p := &nfaParser{src: pattern}
	p.parseAlt()
	if p.pos != len(p.src) {
		panic("shapeprep: bad pattern " + pattern)
	}
	p.emit(nfaInst{op: nfaMatch})
	return p.prog
}

func (p *nfaParser) emit(i nfaInst) int32 {
	p.prog = append(p.prog, i)
	return int32(len(p.prog) - 1)
}

func (p *nfaParser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

// insert places an instruction before the code that starts at at, moving the
// code up and fixing its jump targets.
func (p *nfaParser) insert(at int32, in nfaInst) {
	p.prog = append(p.prog, nfaInst{})
	copy(p.prog[at+1:], p.prog[at:])
	p.prog[at] = in
	for k := int(at) + 1; k < len(p.prog); k++ {
		if p.prog[k].op == nfaSplit || p.prog[k].op == nfaJmp {
			if p.prog[k].x >= at {
				p.prog[k].x++
			}
			if p.prog[k].op == nfaSplit && p.prog[k].y >= at {
				p.prog[k].y++
			}
		}
	}
}

// parseAlt parses alternatives; the code it emits falls through to the
// instruction after it. a|b becomes: split L1, L2; L1: a; jmp end; L2: b.
func (p *nfaParser) parseAlt() {
	start := int32(len(p.prog))
	p.parseCat()
	if p.peek() != '|' {
		return
	}
	p.pos++
	p.insert(start, nfaInst{op: nfaSplit})
	j := p.emit(nfaInst{op: nfaJmp})
	p.prog[start].x, p.prog[start].y = start+1, int32(len(p.prog))
	p.parseAlt()
	p.prog[j].x = int32(len(p.prog))
}

func (p *nfaParser) parseCat() {
	for {
		c := p.peek()
		if c == 0 || c == '|' || c == ')' {
			return
		}
		p.parseRep()
	}
}

func (p *nfaParser) parseRep() {
	start := int32(len(p.prog))
	p.parseAtom()
	switch p.peek() {
	case '?':
		p.pos++
		p.insert(start, nfaInst{op: nfaSplit})
		p.prog[start].x, p.prog[start].y = start+1, int32(len(p.prog))
	case '*':
		p.pos++
		p.insert(start, nfaInst{op: nfaSplit})
		j := p.emit(nfaInst{op: nfaJmp, x: start})
		p.prog[start].x, p.prog[start].y = start+1, j+1
	case '+':
		p.pos++
		p.emit(nfaInst{op: nfaSplit, x: start, y: int32(len(p.prog)) + 1})
	}
}

func (p *nfaParser) parseAtom() {
	c := p.peek()
	switch c {
	case '(':
		p.pos++
		if p.pos+1 < len(p.src) && p.src[p.pos] == '?' && p.src[p.pos+1] == ':' {
			p.pos += 2
		}
		p.parseAlt()
		if p.peek() != ')' {
			panic("shapeprep: missing ) in " + p.src)
		}
		p.pos++
	case '[':
		p.pos++
		in := nfaInst{op: nfaSet}
		for p.peek() != ']' {
			if p.pos >= len(p.src) {
				panic("shapeprep: missing ] in " + p.src)
			}
			b := p.src[p.pos]
			in.set[b>>6] |= 1 << (b & 63)
			p.pos++
		}
		p.pos++
		p.emit(in)
	case 0, ')', '|', '?', '*', '+', ']':
		panic("shapeprep: unexpected " + string(c) + " in " + p.src)
	default:
		p.pos++
		in := nfaInst{op: nfaSet}
		in.set[c>>6] |= 1 << (c & 63)
		p.emit(in)
	}
}

// longest returns the length of the longest prefix of text the program
// matches, or -1 when none does (an empty match is length 0).
func (pr nfaProg) longest(text []byte, s *nfaScratch) int {
	if cap(s.seen) < len(pr) {
		s.seen = make([]uint32, len(pr))
		s.gen = 0
	}
	s.seen = s.seen[:len(pr)]
	best := -1
	s.cur = s.cur[:0]
	if pr.add(s, &s.cur, 0) {
		best = 0
	}
	for i := 0; i < len(text) && len(s.cur) > 0; i++ {
		c := text[i]
		s.gen++
		if s.gen == 0 { // wrapped: clear the marks
			clear(s.seen)
			s.gen = 1
		}
		s.next = s.next[:0]
		matched := false
		for _, pc := range s.cur {
			in := &pr[pc]
			if in.op == nfaSet && in.set[c>>6]>>(c&63)&1 != 0 {
				if pr.addGen(s, &s.next, pc+1) {
					matched = true
				}
			}
		}
		if matched {
			best = i + 1
		}
		s.cur, s.next = s.next, s.cur
	}
	return best
}

// add starts a new generation and adds pc's closure to list.
func (pr nfaProg) add(s *nfaScratch, list *[]int32, pc int32) bool {
	s.gen++
	if s.gen == 0 {
		clear(s.seen)
		s.gen = 1
	}
	return pr.addGen(s, list, pc)
}

// addGen adds the states reachable from pc without consuming input to list,
// skipping states already added in this generation. It reports whether the
// match state is among them. It uses an explicit stack, so a long chain of
// splits cannot grow the call stack.
func (pr nfaProg) addGen(s *nfaScratch, list *[]int32, pc int32) bool {
	matched := false
	s.stack = append(s.stack[:0], pc)
	for len(s.stack) > 0 {
		pc := s.stack[len(s.stack)-1]
		s.stack = s.stack[:len(s.stack)-1]
		if s.seen[pc] == s.gen {
			continue
		}
		s.seen[pc] = s.gen
		in := &pr[pc]
		switch in.op {
		case nfaJmp:
			s.stack = append(s.stack, in.x)
		case nfaSplit:
			s.stack = append(s.stack, in.y, in.x)
		case nfaMatch:
			matched = true
		default:
			*list = append(*list, pc)
		}
	}
	return matched
}
