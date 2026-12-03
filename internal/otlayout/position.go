package otlayout

// ResolveAttachments turns the links set by mark and cursive lookups into
// final offsets: each attached glyph takes its anchor's offset plus the
// offset of the glyph it hangs from, and a mark is moved back over the
// advances between the two so it lands on its base. It also fixes cycles
// that a hostile font could build, by dropping the link that closes them.
func (b *Buffer) ResolveAttachments() {
	n := b.Len()
	any := false
	for _, t := range b.AttachType[:min(len(b.AttachType), n)] {
		if t != AttachNone {
			any = true
			break
		}
	}
	if !any {
		return
	}
	// Running sums of the advances make the distance between a mark and its
	// base a subtraction, however many marks hang from one base.
	b.prefix = b.prefix[:0]
	b.prefixY = b.prefixY[:0]
	var sx, sy int64
	for i := range n {
		b.prefix = append(b.prefix, sx)
		b.prefixY = append(b.prefixY, sy)
		sx += int64(b.Ax[i])
		sy += int64(b.Ay[i])
	}
	b.prefix = append(b.prefix, sx)
	b.prefixY = append(b.prefixY, sy)

	if cap(b.state) < n {
		b.state = make([]uint8, n)
	}
	state := b.state[:n]
	clear(state)
	for i := range n {
		if b.AttachType[i] == AttachNone || state[i] != 0 {
			continue
		}
		// Walk up to the first glyph that is resolved or is a root, then
		// resolve back down. The stack replaces recursion.
		b.stack = b.stack[:0]
		cur := i
		for {
			state[cur] = 1
			b.stack = append(b.stack, int32(cur))
			p := cur + int(b.AttachChain[cur])
			if p < 0 || p >= n || p == cur {
				b.AttachType[cur] = AttachNone
				break
			}
			if b.AttachType[p] == AttachNone || state[p] == 2 {
				break
			}
			if state[p] == 1 {
				b.AttachType[cur] = AttachNone // cycle
				break
			}
			cur = p
		}
		for k := len(b.stack) - 1; k >= 0; k-- {
			c := int(b.stack[k])
			state[c] = 2
			if b.AttachType[c] != AttachNone {
				b.resolveOne(c)
			}
		}
	}
}

func (b *Buffer) resolveOne(c int) {
	p := c + int(b.AttachChain[c])
	if b.AttachType[c] == AttachMark {
		b.Dx[c] += b.Dx[p]
		b.Dy[c] += b.Dy[p]
		if b.Dir == RTL {
			b.Dx[c] += int32(b.prefix[c+1] - b.prefix[p+1])
			b.Dy[c] += int32(b.prefixY[c+1] - b.prefixY[p+1])
		} else if p < c {
			b.Dx[c] -= int32(b.prefix[c] - b.prefix[p])
			b.Dy[c] -= int32(b.prefixY[c] - b.prefixY[p])
		}
		return
	}
	// Cursive: the advances were adjusted when the lookup applied; only the
	// vertical offset follows the chain.
	b.Dy[c] += b.Dy[p]
}

// ZeroMarkAdvances sets the advance of every glyph classed as a mark to 0.
// Shapers call it after positioning, as the default shaper does for fonts
// whose marks carry width in hmtx.
func (b *Buffer) ZeroMarkAdvances() {
	for i := range b.Props {
		if b.Props[i]&PropMark != 0 && b.Props[i]&PropSpacingMark == 0 && i < len(b.Ax) {
			b.Ax[i], b.Ay[i] = 0, 0
		}
	}
}
