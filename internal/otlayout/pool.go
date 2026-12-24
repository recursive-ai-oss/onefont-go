package otlayout

// A Pool is the budget of one call that shapes a text as many runs. Each run
// keeps the budgets it would have alone, and draws them from the pool, which
// gets the fixed part once and then what each run's glyphs add. So a text cut
// into a million runs can ask for no more work and no more glyphs than the
// same text shaped as one run, and a single run is bounded as it always was.
// The zero Pool is ready for a call.
type Pool struct {
	work    [3]int // left for each pass
	floored [3]bool
	glyphs  int    // glyphs of the runs so far, as they entered substitution
	grown   int    // glyphs substitutions have added to them
	used    [3]int // work each pass has done
}

const (
	poolGSUB = iota
	poolGPOS
	poolMorx
)

// maxTableWork is the most one table does in one call, however long the text:
// the glyphs its lookups walk over and the rest of what is charged.
const maxTableWork = 1 << 28

// callGrowth is how many glyphs one call of n glyphs may add, over all its
// runs: seven for each and 256, and at most 2^20 or the length itself.
func callGrowth(n int) int {
	return min(7*n+256, max(maxExtra, n))
}

// AddRun records that a run of n glyphs is about to be substituted.
func (p *Pool) AddRun(n int) { p.glyphs += n }

// grant returns the work a pass over n glyphs may take: what it would have
// alone (own), or what is left in the pool.
func (b *Buffer) grant(pass, n, perGlyph, floor, own int) int {
	p := b.Pool
	if p == nil {
		return min(own, maxTableWork)
	}
	if !p.floored[pass] {
		p.floored[pass] = true
		p.work[pass] += floor
	}
	p.work[pass] += n * perGlyph
	return min(own, max(p.work[pass], 0), maxTableWork-p.used[pass])
}

// spend takes what a pass used of its grant out of the pool.
func (b *Buffer) spend(pass, granted, left int) {
	if b.Pool != nil {
		b.Pool.work[pass] -= granted - max(left, 0)
		b.Pool.used[pass] += granted - max(left, 0)
	}
}

// lengthLimit is the length a run of n glyphs may grow to: its own limit,
// further cut to the glyphs the call may still add.
func (b *Buffer) lengthLimit(n, own int) int {
	if b.Pool == nil {
		return min(own, n+callGrowth(n))
	}
	return min(own, n+max(callGrowth(b.Pool.glyphs)-b.Pool.grown, 0))
}

func (b *Buffer) grew(before int) {
	if b.Pool != nil {
		b.Pool.grown += max(b.Len()-before, 0)
	}
}
