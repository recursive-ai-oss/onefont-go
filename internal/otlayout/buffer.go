package otlayout

// Direction is the direction of a run. Buffers stay in logical order while
// layout tables are applied, in both directions.
type Direction uint8

// Run directions.
const (
	LTR Direction = iota
	RTL
)

// Glyphs holds the per-glyph state as parallel slices, all the same length.
type Glyphs struct {
	ID       []uint32 // glyph ID
	Cluster  []uint32 // cluster value
	Mask     []uint32 // feature mask bits the glyph takes part in
	Props    []uint32 // Prop* bits and the mark attachment class
	Cp       []uint32 // the character the glyph came from, for shapers
	Src      []uint32 // index of the character in the text given to the engine that the glyph stands for
	Syllable []uint8  // syllable number set by a shaper; 0 means none
	LigID    []uint16 // ligature the glyph or mark belongs to; 0 means none
	LigComp  []uint8  // for a mark: component it follows; for a ligature: its component count
}

// Len returns the number of glyphs.
func (g *Glyphs) Len() int { return len(g.ID) }

func (g *Glyphs) truncate(n int) {
	g.ID = g.ID[:n]
	g.Cluster = g.Cluster[:n]
	g.Mask = g.Mask[:n]
	g.Props = g.Props[:n]
	g.Cp = g.Cp[:n]
	g.Src = g.Src[:n]
	g.Syllable = g.Syllable[:n]
	g.LigID = g.LigID[:n]
	g.LigComp = g.LigComp[:n]
}

// push appends glyph i of src.
func (g *Glyphs) push(src *Glyphs, i int) {
	g.ID = append(g.ID, src.ID[i])
	g.Cluster = append(g.Cluster, src.Cluster[i])
	g.Mask = append(g.Mask, src.Mask[i])
	g.Props = append(g.Props, src.Props[i])
	g.Cp = append(g.Cp, src.Cp[i])
	g.Src = append(g.Src, src.Src[i])
	g.Syllable = append(g.Syllable, src.Syllable[i])
	g.LigID = append(g.LigID, src.LigID[i])
	g.LigComp = append(g.LigComp, src.LigComp[i])
}

// set copies glyph j of src over glyph i.
func (g *Glyphs) set(i int, src *Glyphs, j int) {
	g.ID[i] = src.ID[j]
	g.Cluster[i] = src.Cluster[j]
	g.Mask[i] = src.Mask[j]
	g.Props[i] = src.Props[j]
	g.Cp[i] = src.Cp[j]
	g.Src[i] = src.Src[j]
	g.Syllable[i] = src.Syllable[j]
	g.LigID[i] = src.LigID[j]
	g.LigComp[i] = src.LigComp[j]
}

// openGap inserts k zeroed glyphs at index at.
func (g *Glyphs) openGap(at, k int) {
	n := len(g.ID)
	for range k {
		g.ID = append(g.ID, 0)
		g.Cluster = append(g.Cluster, 0)
		g.Mask = append(g.Mask, 0)
		g.Props = append(g.Props, 0)
		g.Cp = append(g.Cp, 0)
		g.Src = append(g.Src, 0)
		g.Syllable = append(g.Syllable, 0)
		g.LigID = append(g.LigID, 0)
		g.LigComp = append(g.LigComp, 0)
	}
	copy(g.ID[at+k:], g.ID[at:n])
	copy(g.Cluster[at+k:], g.Cluster[at:n])
	copy(g.Mask[at+k:], g.Mask[at:n])
	copy(g.Props[at+k:], g.Props[at:n])
	copy(g.Cp[at+k:], g.Cp[at:n])
	copy(g.Src[at+k:], g.Src[at:n])
	copy(g.Syllable[at+k:], g.Syllable[at:n])
	copy(g.LigID[at+k:], g.LigID[at:n])
	copy(g.LigComp[at+k:], g.LigComp[at:n])
}

// swap exchanges the contents of two glyph sets.
func (g *Glyphs) swap(o *Glyphs) { *g, *o = *o, *g }

// Positions holds each glyph's placement in font units, y up.
type Positions struct {
	Ax, Ay []int32 // advances
	Dx, Dy []int32 // offsets from the pen position

	// Attachment links set by lookups and resolved by ResolveAttachments:
	// AttachType is AttachNone, AttachMark or AttachCursive; AttachChain is
	// the signed index distance to the glyph this one is attached to.
	AttachType  []uint8
	AttachChain []int32
}

// Attachment kinds.
const (
	AttachNone uint8 = iota
	AttachMark
	AttachCursive
)

// Buffer is the glyph run a plan works on. It is reused between runs:
// Reset keeps the allocated slices.
type Buffer struct {
	moved []glyphRec // scratch of morx rearrangement

	Glyphs
	Positions
	Dir Direction

	// Overflow is set when a substitution was refused because it would have
	// grown the buffer past its growth limit. Reset clears it.
	Overflow bool

	// Pool, when set, is the budget of the whole call this run is part of.
	Pool *Pool
	// Wide counts the variation regions summed for long rows by the run, when
	// there is no Pool to count them for the call. The caller clears it.
	Wide int

	out     Glyphs
	haveOut bool // lookup output is being built in out; otherwise edits are in place
	idx     int
	nextLig uint16
	morxMax int // length morx insertions may grow the run to
	state   []uint8
	prefix  []int64
	prefixY []int64
	stack   []int32
}

// Reset empties the buffer and keeps its storage.
func (b *Buffer) Reset() {
	b.Glyphs.truncate(0)
	b.out.truncate(0)
	b.Ax, b.Ay, b.Dx, b.Dy = b.Ax[:0], b.Ay[:0], b.Dx[:0], b.Dy[:0]
	b.AttachType, b.AttachChain = b.AttachType[:0], b.AttachChain[:0]
	b.idx = 0
	b.nextLig = 0
	b.Overflow = false
}

// Add appends a glyph for character cp (0 when there is none) with the given
// glyph ID and cluster. Mask and Props start as 0.
func (b *Buffer) Add(cp rune, gid uint32, cluster uint32) {
	b.ID = append(b.ID, gid)
	b.Cluster = append(b.Cluster, cluster)
	b.Mask = append(b.Mask, 0)
	b.Props = append(b.Props, 0)
	b.Cp = append(b.Cp, uint32(cp))
	b.Src = append(b.Src, uint32(len(b.Src)))
	b.Syllable = append(b.Syllable, 0)
	b.LigID = append(b.LigID, 0)
	b.LigComp = append(b.LigComp, 0)
}

// SetMask sets the mask of every glyph.
func (b *Buffer) SetMask(m uint32) {
	for i := range b.Mask {
		b.Mask[i] = m
	}
}

// InitGlyphProps sets every glyph's class bits from the GDEF glyph class,
// keeping the shaper's flag bits. For a font without glyph classes it leaves
// the class bits as the caller set them, so a shaper can guess marks from the
// characters.
func (b *Buffer) InitGlyphProps(g *GDEF) {
	if !g.HasGlyphClasses() {
		return
	}
	for i, id := range b.ID {
		b.Props[i] = b.Props[i]&^(PropClassMask|propAttachMask) | g.classProps(id)
	}
}

// PreparePositions sizes the position slices to the glyph count and zeroes
// them. Call it after the substitution pass and before setting advances.
func (b *Buffer) PreparePositions() {
	n := b.Len()
	b.Ax = zeroed32(b.Ax, n)
	b.Ay = zeroed32(b.Ay, n)
	b.Dx = zeroed32(b.Dx, n)
	b.Dy = zeroed32(b.Dy, n)
	b.AttachChain = zeroed32(b.AttachChain, n)
	if cap(b.AttachType) < n {
		b.AttachType = make([]uint8, n)
	} else {
		b.AttachType = b.AttachType[:n]
		clear(b.AttachType)
	}
}

func zeroed32(s []int32, n int) []int32 {
	if cap(s) < n {
		return make([]int32, n)
	}
	s = s[:n]
	clear(s)
	return s
}

// Reverse reverses the glyphs and positions, for turning a logical-order
// right-to-left run into visual order.
func (b *Buffer) Reverse() {
	n := b.Len()
	pos := len(b.Ax) == n
	for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
		b.ID[i], b.ID[j] = b.ID[j], b.ID[i]
		b.Cluster[i], b.Cluster[j] = b.Cluster[j], b.Cluster[i]
		b.Mask[i], b.Mask[j] = b.Mask[j], b.Mask[i]
		b.Props[i], b.Props[j] = b.Props[j], b.Props[i]
		b.Cp[i], b.Cp[j] = b.Cp[j], b.Cp[i]
		b.Src[i], b.Src[j] = b.Src[j], b.Src[i]
		b.Syllable[i], b.Syllable[j] = b.Syllable[j], b.Syllable[i]
		b.LigID[i], b.LigID[j] = b.LigID[j], b.LigID[i]
		b.LigComp[i], b.LigComp[j] = b.LigComp[j], b.LigComp[i]
		if pos {
			b.Ax[i], b.Ax[j] = b.Ax[j], b.Ax[i]
			b.Ay[i], b.Ay[j] = b.Ay[j], b.Ay[i]
			b.Dx[i], b.Dx[j] = b.Dx[j], b.Dx[i]
			b.Dy[i], b.Dy[j] = b.Dy[j], b.Dy[i]
		}
	}
}

// MergeClusters gives glyphs [start,end) their smallest cluster value and
// extends the range over neighbours that shared a cluster with its ends, so
// clusters stay monotone and whole.
func (b *Buffer) MergeClusters(start, end int) {
	b.mergeRange(start, end)
}

func (b *Buffer) mergeRange(start, end int) (walked int) {
	if start < 0 {
		start = 0
	}
	if end > b.Len() {
		end = b.Len()
	}
	if end-start < 2 {
		return 0
	}
	return mergeClusters(b.Cluster, 0, start, end)
}

// mergeClusters merges c[start:end] as MergeClusters does, without extending
// the range below floor. It returns how many values it walked outside the
// range, which a font can make long.
func mergeClusters(c []uint32, floor, start, end int) (walked int) {
	lo := c[start]
	for i := start + 1; i < end; i++ {
		lo = min(lo, c[i])
	}
	// A side whose edge already has the lowest value is left alone: the values
	// equal to it would not change, and text that is one long cluster would be
	// walked again at every merge.
	from, to := start, end
	if c[end-1] != lo {
		for to < len(c) && c[to-1] == c[to] {
			to++
		}
	}
	if c[start] != lo {
		for from > floor && c[from-1] == c[from] {
			from--
		}
	}
	for i := from; i < to; i++ {
		c[i] = lo
	}
	return start - from + to - end
}

func (b *Buffer) allocLigID() uint16 {
	b.nextLig++
	if b.nextLig == 0 {
		b.nextLig = 1
	}
	return b.nextLig
}
