package onefont

import (
	"math"
	"slices"
)

// Type 2 charstring limits (Adobe TN #5177, Appendix B): the argument stack
// holds 48 numbers and subroutines nest 10 deep. The stack allows twice the
// specified depth and subroutines six more levels than specified, which
// fonts in the wild need, and the total work per glyph is capped so a
// subroutine that calls itself twice at every level cannot run for ever.
const (
	csStackMax   = 513 // the CFF2 limit; CFF1 charstrings stop at csStack1Max
	csStack1Max  = 96
	csScalarsMax = 512 // blend needs n*(k+1) <= 513 operands, so k < 513
	csCallMax    = 16
	csStepsMax   = 1 << 18
	csTransients = 32
)

type csFrame struct {
	code []byte
	pos  int
}

// charstring is the interpreter state for one glyph. It keeps its own call
// stack, so subroutine nesting never recurses on the Go stack.
type charstring struct {
	font  *cffFont
	local *cffIndex
	sink  PathSink

	stack [csStackMax]float64
	sp    int
	limit int // argument stack depth: csStack1Max for CFF, csStackMax for CFF2
	trans [csTransients]float64

	calls [csCallMax]csFrame
	depth int

	x, y      float64
	open      bool // a contour is open on the sink
	stems     int
	haveWidth bool
	steps     int

	// CFF2 variation: blend scales its deltas by the scalars of the regions
	// of the item variation data subtable vsindex selects.
	cff2   bool
	coords []int16
	scal   [csScalarsMax]float64
	nscal  int
}

// reset prepares the interpreter for one glyph of font c with private data
// priv. It sets only what a run reads, so a pooled charstring is reused
// without clearing its large arrays.
func (c *charstring) reset(font *cffFont, priv *cffPrivate, sink PathSink, coords []int16) error {
	c.font, c.local, c.sink = font, &priv.subrs, sink
	c.sp, c.depth, c.steps, c.stems = 0, 0, 0, 0
	// The transient array belongs to one charstring; a value left by the
	// previous glyph must not be readable by this one.
	c.trans = [csTransients]float64{}
	c.x, c.y, c.open = 0, 0, false
	c.cff2, c.coords, c.nscal = font.cff2, coords, 0
	c.haveWidth = font.cff2 // CFF2 charstrings carry no width
	c.limit = csStack1Max
	if font.cff2 {
		c.limit = csStackMax
		return c.vsindex(priv.vsindex)
	}
	return nil
}

// vsindex selects the item variation data subtable whose regions blend uses.
func (c *charstring) vsindex(i int) error {
	st := c.font.store
	if st == nil {
		c.nscal = 0
		return nil
	}
	if i < 0 || i >= st.NumSets() || st.NumRegions(i) > csScalarsMax {
		return c.fail("vsindex outside the variation store")
	}
	// Choosing a data subtable works out a scalar for each of its regions.
	c.steps += st.NumRegions(i)
	if c.steps > csStepsMax {
		return c.fail("too many operators")
	}
	c.nscal = len(st.Scalars(i, c.coords, c.scal[:0]))
	return nil
}

func subrBias(n int) int {
	switch {
	case n < 1240:
		return 107
	case n < 33900:
		return 1131
	}
	return 32768
}

func (c *charstring) fail(detail string) error { return invalid("CFF charstring", detail) }

func (c *charstring) push(v float64) error {
	if c.sp >= c.limit {
		return c.fail("argument stack overflow")
	}
	c.stack[c.sp] = v
	c.sp++
	return nil
}

func (c *charstring) moveTo(dx, dy float64) {
	c.closePath()
	c.x += dx
	c.y += dy
	c.sink.MoveTo(float32(c.x), float32(c.y))
	c.open = true
}

func (c *charstring) closePath() {
	if c.open {
		c.sink.Close()
		c.open = false
	}
}

// ensureOpen starts a contour at the current point when a drawing operator
// comes before any moveto, which the specification forbids but fonts do.
func (c *charstring) ensureOpen() {
	if !c.open {
		c.sink.MoveTo(float32(c.x), float32(c.y))
		c.open = true
	}
}

func (c *charstring) lineTo(dx, dy float64) {
	c.ensureOpen()
	c.x += dx
	c.y += dy
	c.sink.LineTo(float32(c.x), float32(c.y))
}

func (c *charstring) curveTo(d1x, d1y, d2x, d2y, d3x, d3y float64) {
	c.ensureOpen()
	x1, y1 := c.x+d1x, c.y+d1y
	x2, y2 := x1+d2x, y1+d2y
	c.x, c.y = x2+d3x, y2+d3y
	c.sink.CubicTo(float32(x1), float32(y1), float32(x2), float32(y2), float32(c.x), float32(c.y))
}

// takeWidth drops the optional leading width argument of the first
// stack-clearing operator when the argument count says it is there.
func (c *charstring) takeWidth(hasWidth bool) {
	if !c.haveWidth {
		c.haveWidth = true
		if hasWidth {
			copy(c.stack[:], c.stack[1:c.sp])
			c.sp--
		}
	}
}

// run interprets one glyph's charstring and draws it. It returns an error for
// any malformed operator, argument shortage, or exceeded limit.
func (c *charstring) run(code []byte) error {
	cur := csFrame{code: code}
	for {
		if cur.pos >= len(cur.code) {
			// End of a subroutine without return, or of the glyph without endchar.
			if c.depth == 0 {
				c.closePath()
				return nil
			}
			c.depth--
			cur = c.calls[c.depth]
			continue
		}
		c.steps++
		if c.steps > csStepsMax {
			return c.fail("too many operators")
		}
		b := int(cur.code[cur.pos])
		cur.pos++
		switch {
		case b >= 32 && b <= 246:
			if err := c.push(float64(b - 139)); err != nil {
				return err
			}
		case b >= 247 && b <= 250:
			if cur.pos >= len(cur.code) {
				return c.fail("number cut short")
			}
			v := float64((b-247)*256 + int(cur.code[cur.pos]) + 108)
			cur.pos++
			if err := c.push(v); err != nil {
				return err
			}
		case b >= 251 && b <= 254:
			if cur.pos >= len(cur.code) {
				return c.fail("number cut short")
			}
			v := float64(-(b-251)*256 - int(cur.code[cur.pos]) - 108)
			cur.pos++
			if err := c.push(v); err != nil {
				return err
			}
		case b == 28:
			if cur.pos+2 > len(cur.code) {
				return c.fail("number cut short")
			}
			v := float64(int16(u16(cur.code, cur.pos)))
			cur.pos += 2
			if err := c.push(v); err != nil {
				return err
			}
		case b == 255: // 16.16 fixed point
			if cur.pos+4 > len(cur.code) {
				return c.fail("number cut short")
			}
			v := float64(int32(u32(cur.code, cur.pos))) / 65536
			cur.pos += 4
			if err := c.push(v); err != nil {
				return err
			}
		default:
			done, err := c.operator(b, &cur)
			if err != nil {
				return err
			}
			if done {
				c.closePath()
				return nil
			}
		}
	}
}

// operator executes one operator. It returns done when endchar ends the glyph.
func (c *charstring) operator(op int, cur *csFrame) (done bool, err error) {
	s := c.stack[:c.sp]
	switch op {
	case 1, 3, 18, 23: // hstem, vstem, hstemhm, vstemhm
		c.takeWidth(c.sp&1 == 1)
		c.stems += c.sp / 2
		c.sp = 0
	case 19, 20: // hintmask, cntrmask: leading stem arguments are an implicit vstem
		c.takeWidth(c.sp&1 == 1)
		c.stems += c.sp / 2
		c.sp = 0
		n := (c.stems + 7) / 8
		if cur.pos+n > len(cur.code) {
			return false, c.fail("hint mask outside the charstring")
		}
		cur.pos += n
	case 21: // rmoveto
		c.takeWidth(c.sp > 2)
		if c.sp < 2 {
			return false, c.fail("rmoveto needs two arguments")
		}
		c.moveTo(c.stack[c.sp-2], c.stack[c.sp-1])
		c.sp = 0
	case 22: // hmoveto
		c.takeWidth(c.sp > 1)
		if c.sp < 1 {
			return false, c.fail("hmoveto needs an argument")
		}
		c.moveTo(c.stack[c.sp-1], 0)
		c.sp = 0
	case 4: // vmoveto
		c.takeWidth(c.sp > 1)
		if c.sp < 1 {
			return false, c.fail("vmoveto needs an argument")
		}
		c.moveTo(0, c.stack[c.sp-1])
		c.sp = 0
	case 5: // rlineto
		for i := 0; i+2 <= len(s); i += 2 {
			c.lineTo(s[i], s[i+1])
		}
		c.sp = 0
	case 6, 7: // hlineto, vlineto: alternate horizontal and vertical lines
		horiz := op == 6
		for _, v := range s {
			if horiz {
				c.lineTo(v, 0)
			} else {
				c.lineTo(0, v)
			}
			horiz = !horiz
		}
		c.sp = 0
	case 8: // rrcurveto
		for i := 0; i+6 <= len(s); i += 6 {
			c.curveTo(s[i], s[i+1], s[i+2], s[i+3], s[i+4], s[i+5])
		}
		c.sp = 0
	case 24: // rcurveline: curves, then one line
		i := 0
		for ; i+8 <= len(s); i += 6 {
			c.curveTo(s[i], s[i+1], s[i+2], s[i+3], s[i+4], s[i+5])
		}
		if i+2 <= len(s) {
			c.lineTo(s[i], s[i+1])
		}
		c.sp = 0
	case 25: // rlinecurve: lines, then one curve
		i := 0
		for ; i+8 <= len(s); i += 2 {
			c.lineTo(s[i], s[i+1])
		}
		if i+6 <= len(s) {
			c.curveTo(s[i], s[i+1], s[i+2], s[i+3], s[i+4], s[i+5])
		}
		c.sp = 0
	case 26: // vvcurveto: an optional leading dx1, then dya dxb dyb dyc groups
		i, dx1 := 0, 0.0
		if len(s)&1 == 1 {
			dx1, i = s[0], 1
		}
		for ; i+4 <= len(s); i += 4 {
			c.curveTo(dx1, s[i], s[i+1], s[i+2], 0, s[i+3])
			dx1 = 0
		}
		c.sp = 0
	case 27: // hhcurveto: an optional leading dy1, then dxa dxb dyb dxc groups
		i, dy1 := 0, 0.0
		if len(s)&1 == 1 {
			dy1, i = s[0], 1
		}
		for ; i+4 <= len(s); i += 4 {
			c.curveTo(s[i], dy1, s[i+1], s[i+2], s[i+3], 0)
			dy1 = 0
		}
		c.sp = 0
	case 30, 31: // vhcurveto, hvcurveto: curves alternate between horizontal and vertical starts
		horiz := op == 31
		for i := 0; i+4 <= len(s); i += 4 {
			extra := 0.0
			if len(s)-i == 5 {
				extra = s[i+4]
			}
			if horiz {
				c.curveTo(s[i], 0, s[i+1], s[i+2], extra, s[i+3])
			} else {
				c.curveTo(0, s[i], s[i+1], s[i+2], s[i+3], extra)
			}
			horiz = !horiz
		}
		c.sp = 0
	case 10, 29: // callsubr, callgsubr
		if c.sp < 1 {
			return false, c.fail("subroutine call without an index")
		}
		c.sp--
		ix := c.local
		if op == 29 {
			ix = &c.font.gsubrs
		}
		n := int(c.stack[c.sp]) + subrBias(ix.count)
		if c.stack[c.sp] != math.Trunc(c.stack[c.sp]) || math.Abs(c.stack[c.sp]) > 1<<20 {
			return false, c.fail("subroutine index is not a small integer")
		}
		code, ok := ix.get(n)
		if !ok {
			return false, c.fail("subroutine index outside the INDEX")
		}
		if c.depth >= csCallMax {
			return false, c.fail("subroutines nest too deeply")
		}
		c.calls[c.depth] = *cur
		c.depth++
		*cur = csFrame{code: code}
	case 15: // vsindex (CFF2)
		if !c.cff2 || c.sp < 1 {
			return false, c.fail("vsindex outside CFF2 or without an argument")
		}
		c.sp--
		return false, c.vsindex(int(c.stack[c.sp]))
	case 16: // blend (CFF2): n defaults, then n*k region deltas
		if !c.cff2 || c.sp < 1 {
			return false, c.fail("blend outside CFF2 or without an argument")
		}
		c.sp--
		n, k := int(c.stack[c.sp]), c.nscal
		if n < 0 || n > c.sp || n*(k+1) > c.sp {
			return false, c.fail("blend arguments missing")
		}
		base := c.sp - n*(k+1)
		for i := range n {
			v := c.stack[base+i]
			for j := range k {
				v += c.scal[j] * c.stack[base+n+i*k+j]
			}
			c.stack[base+i] = v
		}
		c.sp = base + n
	case 11: // return
		if c.depth == 0 {
			return false, c.fail("return outside a subroutine")
		}
		c.depth--
		*cur = c.calls[c.depth]
	case 14: // endchar; the four-argument accent form is not composed
		c.takeWidth(c.sp == 1 || c.sp == 5)
		c.sp = 0
		return true, nil
	case 12:
		if cur.pos >= len(cur.code) {
			return false, c.fail("escape operator cut short")
		}
		e := int(cur.code[cur.pos])
		cur.pos++
		return false, c.escape(e)
	default:
		return false, c.fail("reserved operator")
	}
	return false, nil
}

// escape runs the two-byte operators: the flexes and the deprecated
// arithmetic, storage and conditional operators.
func (c *charstring) escape(op int) error {
	s := c.stack[:c.sp]
	switch op {
	case 35: // flex
		if len(s) < 12 {
			return c.fail("flex needs 12 arguments")
		}
		c.curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
		c.curveTo(s[6], s[7], s[8], s[9], s[10], s[11])
		c.sp = 0
	case 34: // hflex
		if len(s) < 7 {
			return c.fail("hflex needs 7 arguments")
		}
		c.curveTo(s[0], 0, s[1], s[2], s[3], 0)
		c.curveTo(s[4], 0, s[5], -s[2], s[6], 0)
		c.sp = 0
	case 36: // hflex1
		if len(s) < 9 {
			return c.fail("hflex1 needs 9 arguments")
		}
		c.curveTo(s[0], s[1], s[2], s[3], s[4], 0)
		c.curveTo(s[5], 0, s[6], s[7], s[8], -(s[1] + s[3] + s[7]))
		c.sp = 0
	case 37: // flex1: the sixth point returns to the start's x or y, whichever moved less
		if len(s) < 11 {
			return c.fail("flex1 needs 11 arguments")
		}
		dx := s[0] + s[2] + s[4] + s[6] + s[8]
		dy := s[1] + s[3] + s[5] + s[7] + s[9]
		c.curveTo(s[0], s[1], s[2], s[3], s[4], s[5])
		if math.Abs(dx) > math.Abs(dy) {
			c.curveTo(s[6], s[7], s[8], s[9], s[10], -dy)
		} else {
			c.curveTo(s[6], s[7], s[8], s[9], -dx, s[10])
		}
		c.sp = 0
	case 3, 4, 5, 9, 10, 11, 12, 14, 15, 18, 20, 21, 22, 23, 24, 26, 27, 28, 29, 30:
		return c.arith(op)
	default:
		return c.fail("reserved escape operator")
	}
	return nil
}

// arith runs the deprecated arithmetic operators of TN #5177 section 4.
func (c *charstring) arith(op int) error {
	need := func(n int) error {
		if c.sp < n {
			return c.fail("operator lacks arguments")
		}
		return nil
	}
	b2f := func(b bool) float64 {
		if b {
			return 1
		}
		return 0
	}
	st := &c.stack
	switch op {
	case 3, 4, 12, 15, 24, 10, 11: // and, or, div, eq, mul, add, sub
		if err := need(2); err != nil {
			return err
		}
		a, b := st[c.sp-2], st[c.sp-1]
		c.sp--
		switch op {
		case 3:
			st[c.sp-1] = b2f(a != 0 && b != 0)
		case 4:
			st[c.sp-1] = b2f(a != 0 || b != 0)
		case 12:
			if b == 0 {
				return c.fail("division by zero")
			}
			st[c.sp-1] = a / b
		case 15:
			st[c.sp-1] = b2f(a == b)
		case 24:
			st[c.sp-1] = a * b
		case 10:
			st[c.sp-1] = a + b
		case 11:
			st[c.sp-1] = a - b
		}
	case 5, 9, 14, 26: // not, abs, neg, sqrt
		if err := need(1); err != nil {
			return err
		}
		v := st[c.sp-1]
		switch op {
		case 5:
			v = b2f(v == 0)
		case 9:
			v = math.Abs(v)
		case 14:
			v = -v
		case 26:
			v = math.Sqrt(math.Abs(v))
		}
		st[c.sp-1] = v
	case 18: // drop
		if err := need(1); err != nil {
			return err
		}
		c.sp--
	case 27: // dup
		if err := need(1); err != nil {
			return err
		}
		return c.push(st[c.sp-1])
	case 28: // exch
		if err := need(2); err != nil {
			return err
		}
		st[c.sp-1], st[c.sp-2] = st[c.sp-2], st[c.sp-1]
	case 29: // index
		if err := need(1); err != nil {
			return err
		}
		i := int(st[c.sp-1])
		if i < 0 {
			i = 0
		}
		if i >= c.sp-1 {
			return c.fail("index outside the stack")
		}
		st[c.sp-1] = st[c.sp-2-i]
	case 30: // roll
		if err := need(2); err != nil {
			return err
		}
		n, j := int(st[c.sp-2]), int(st[c.sp-1])
		c.sp -= 2
		if n < 0 || n > c.sp {
			return c.fail("roll outside the stack")
		}
		if n > 0 {
			// Each value moved counts against the operator limit: a roll of the
			// whole stack is as dear as that many operators.
			c.steps += n - 1
			if c.steps > csStepsMax {
				return c.fail("too many operators")
			}
			j %= n
			if j < 0 {
				j += n
			}
			// A rotation by j, in place.
			seg := st[c.sp-n : c.sp]
			slices.Reverse(seg)
			slices.Reverse(seg[:j])
			slices.Reverse(seg[j:])
		}
	case 20: // put
		if err := need(2); err != nil {
			return err
		}
		i := int(st[c.sp-1])
		if i < 0 || i >= csTransients {
			return c.fail("transient array index out of range")
		}
		c.trans[i] = st[c.sp-2]
		c.sp -= 2
	case 21: // get
		if err := need(1); err != nil {
			return err
		}
		i := int(st[c.sp-1])
		if i < 0 || i >= csTransients {
			return c.fail("transient array index out of range")
		}
		st[c.sp-1] = c.trans[i]
	case 22: // ifelse
		if err := need(4); err != nil {
			return err
		}
		s1, s2, v1, v2 := st[c.sp-4], st[c.sp-3], st[c.sp-2], st[c.sp-1]
		c.sp -= 3
		if v1 > v2 {
			st[c.sp-1] = s2
		} else {
			st[c.sp-1] = s1
		}
	case 23: // random: deterministic by design
		return c.push(0.5)
	}
	return nil
}
