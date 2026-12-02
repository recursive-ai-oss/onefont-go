package otlayout

import (
	"testing"
	"time"
)

// A context lookup whose records apply lookups that are context lookups
// themselves can multiply work without bound. The nesting limit and the
// work budget must stop it.
func TestNestingBombStops(t *testing.T) {
	// Lookup 0: for glyph 1, run lookup 0 again at the same glyph, 60 times.
	words := []any{3, 1, 60, ref(0)}
	for range 60 {
		words = append(words, 0, 0)
	}
	st := asm(words, cov1(1))
	start := time.Now()
	run := make([]uint32, 200)
	for i := range run {
		run[i] = 1
	}
	b := shapeGSUB(t, nil, one("test", 0), []testLookup{{5, 0, 0, [][]byte{st}}}, run...)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("took %v", d)
	}
	if b.Len() != 200 {
		t.Errorf("length changed to %d", b.Len())
	}

	// The same for positioning lookups.
	pst := asm(append([]any{3, 1, 60, ref(0)}, words[4:]...), cov1(1))
	start = time.Now()
	shapeGPOS(t, nil, one("kern", 0), []testLookup{{7, 0, 0, [][]byte{pst}}}, LTR, nil, run...)
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("gpos took %v", d)
	}
}

// Growth is capped: a lookup that splits a glyph in two and re-applies
// itself to its own output cannot take the buffer past the limit.
func TestGrowthLimit(t *testing.T) {
	mult := asm([]any{1, ref(0), 1, ref(1)}, cov1(1), be(2, 1, 1))
	// Lookup 1: split the glyph (lookup 0), then run lookup 1 on the result.
	st := asm([]any{3, 1, 2, ref(0), 0, 0, 0, 1}, cov1(1))
	run := make([]uint32, 100)
	for i := range run {
		run[i] = 1
	}
	b := shapeGSUB(t, nil, one("test", 1), []testLookup{{2, 0, 0, [][]byte{mult}}, {5, 0, 0, [][]byte{st}}}, run...)
	if limit := max(100*growthFactor, minGrowth); b.Len() > limit {
		t.Errorf("buffer grew to %d, limit %d", b.Len(), limit)
	}
	if b.Len() <= 100 {
		t.Errorf("nothing grew: %d", b.Len())
	}
}

// Offsets, counts and links that point outside their table never panic.
func TestTruncatedTables(t *testing.T) {
	good := layoutTable(one("test", 0, 1), []testLookup{
		{1, 0, 0, [][]byte{single1(1, 2)}},
		{4, 0, 0, [][]byte{ligSub(1, []int{9, 2})}},
	})
	for n := 0; n <= len(good); n++ {
		tbl, err := ParseTable(good[:n], false)
		if err != nil {
			continue
		}
		pb := NewPlanBuilder(tbl, nil, nil, []Tag{TagOf("DFLT")}, nil)
		pb.EnableFeature(TagOf("test"))
		p := pb.Build(nil)
		b := &Buffer{}
		for _, g := range []uint32{1, 2, 1, 2} {
			b.Add('a', g, 0)
		}
		b.SetMask(p.GlobalMask())
		p.ApplyGSUB(b)
	}
}
