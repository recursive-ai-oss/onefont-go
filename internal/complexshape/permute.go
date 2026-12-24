package complexshape

import "recursiveai.org/go/onefont/internal/otlayout"

// permuter reorders ranges of glyphs. It keeps its scratch space between
// calls.
type permuter struct{ perm otlayout.Glyphs }

// apply puts the glyphs of [s, s+len(res)) in the order res (old indices) and
// merges the clusters over the span that changed, so clusters stay whole. It
// reports whether anything moved.
// maxSyllable is the longest syllable whose glyphs are reordered. A written
// syllable has a few dozen glyphs at most.
const maxSyllable = 256

func (p *permuter) apply(b *otlayout.Buffer, s int, res []int) bool {
	if len(res) > maxSyllable {
		return false
	}
	lo, hi := -1, -1
	for k, i := range res {
		if i != s+k {
			if lo < 0 {
				lo = s + k
			}
			hi = s + k + 1
		}
	}
	if lo < 0 {
		return false
	}
	n := len(res)
	g := &p.perm
	g.ID, g.Cluster, g.Mask, g.Props = g.ID[:0], g.Cluster[:0], g.Mask[:0], g.Props[:0]
	g.Cp, g.Src, g.Syllable, g.LigID, g.LigComp = g.Cp[:0], g.Src[:0], g.Syllable[:0], g.LigID[:0], g.LigComp[:0]
	for _, i := range res {
		g.ID = append(g.ID, b.ID[i])
		g.Cluster = append(g.Cluster, b.Cluster[i])
		g.Mask = append(g.Mask, b.Mask[i])
		g.Props = append(g.Props, b.Props[i])
		g.Cp = append(g.Cp, b.Cp[i])
		g.Src = append(g.Src, b.Src[i])
		g.Syllable = append(g.Syllable, b.Syllable[i])
		g.LigID = append(g.LigID, b.LigID[i])
		g.LigComp = append(g.LigComp, b.LigComp[i])
	}
	copy(b.ID[s:s+n], g.ID)
	copy(b.Cluster[s:s+n], g.Cluster)
	copy(b.Mask[s:s+n], g.Mask)
	copy(b.Props[s:s+n], g.Props)
	copy(b.Cp[s:s+n], g.Cp)
	copy(b.Src[s:s+n], g.Src)
	copy(b.Syllable[s:s+n], g.Syllable)
	copy(b.LigID[s:s+n], g.LigID)
	copy(b.LigComp[s:s+n], g.LigComp)
	b.MergeClusters(lo, hi)
	return true
}
