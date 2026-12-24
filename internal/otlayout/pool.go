package otlayout

import "math"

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
	wide    int    // variation regions summed for long rows
}

const (
	poolGSUB = iota
	poolGPOS
	poolMorx
)

// What one table does in one call, the glyphs its lookups walk over and the
// rest of what is charged, is at most maxTableWork, or tableWorkPerGlyph for
// each glyph of a long text: a Nastaliq face honestly needs about 200.
const (
	maxTableWork      = 1 << 28
	tableWorkPerGlyph = 384
)

func tableWork(n int) int {
	return max(maxTableWork, min(n, math.MaxInt32/tableWorkPerGlyph)*tableWorkPerGlyph)
}

// A variation row of more than longRow regions is a long one. One call sums
// no more than maxWideRegions regions of long rows: further ones give no delta.
const (
	longRow        = 64
	maxWideRegions = 1 << 26
)

// sumRow counts a row of n regions and reports whether it may be summed.
func (b *Buffer) sumRow(n int) bool {
	if n <= longRow {
		return true
	}
	sum := &b.Wide
	if b.Pool != nil {
		sum = &b.Pool.wide
	}
	if *sum > maxWideRegions-n {
		return false
	}
	*sum += n
	return true
}

// callGrowth is how many glyphs one call of n glyphs may add, over all its
// runs: seven for each and 256, and at most 2^20 or twice the length.
func callGrowth(n int) int {
	return min(7*n+256, max(maxExtra, 2*n))
}

// AddRun records that a run of n glyphs is about to be substituted.
func (p *Pool) AddRun(n int) { p.glyphs += n }

// grant returns the work a pass over n glyphs may take: what it would have
// alone (own), or what is left in the pool.
func (b *Buffer) grant(pass, n, perGlyph, floor, own int) int {
	p := b.Pool
	if p == nil {
		return min(own, tableWork(n))
	}
	if !p.floored[pass] {
		p.floored[pass] = true
		p.work[pass] += floor
	}
	p.work[pass] += n * perGlyph
	return min(own, max(p.work[pass], 0), max(tableWork(p.glyphs)-p.used[pass], 0))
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
