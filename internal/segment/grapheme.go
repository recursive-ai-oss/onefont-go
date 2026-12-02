package segment

import "recursiveai.org/go/onefont/internal/ucd"

// Graphemes appends to dst the extended grapheme cluster boundaries of text
// (UAX #29 section 3) as rune indices: 0, the start of every cluster, and
// len(text). Empty text has no boundaries (GB1, GB2).
func (s *Segmenter) Graphemes(dst []int, text []rune) []int {
	text = text[:min(len(text), MaxText)]
	n := len(text)
	if n == 0 {
		return dst
	}
	dst = append(dst, 0)

	prev := ucd.GraphemeBreakOf(text[0])
	pict := ucd.ExtendedPictographic(text[0])
	incb := ucd.ConjunctBreakOf(text[0])

	// State carried across characters:
	//   emoji:    "ExtPict Extend*" ends at the previous character (GB11).
	//   zwjEmoji: the previous character is a ZWJ that followed such a sequence.
	//   ri:       number of consecutive regional indicators before this one (GB12, GB13).
	//   conj:     0 none, 1 after InCB=Consonant [Extend Linker]*,
	//             2 after such a sequence that has a Linker (GB9c).
	emoji := pict
	zwjEmoji := false
	ri := 0
	if prev == ucd.GCB_Regional_Indicator {
		ri = 1
	}
	conj := 0
	if incb == ucd.InCB_Consonant {
		conj = 1
	}

	for i := 1; i < n; i++ {
		r := text[i]
		cur := ucd.GraphemeBreakOf(r)
		curPict := ucd.ExtendedPictographic(r)
		curIncb := ucd.ConjunctBreakOf(r)

		brk := true
		switch {
		case prev == ucd.GCB_CR && cur == ucd.GCB_LF: // GB3
			brk = false
		case prev == ucd.GCB_Control || prev == ucd.GCB_CR || prev == ucd.GCB_LF: // GB4
		case cur == ucd.GCB_Control || cur == ucd.GCB_CR || cur == ucd.GCB_LF: // GB5
		case prev == ucd.GCB_L && (cur == ucd.GCB_L || cur == ucd.GCB_V || cur == ucd.GCB_LV || cur == ucd.GCB_LVT): // GB6
			brk = false
		case (prev == ucd.GCB_LV || prev == ucd.GCB_V) && (cur == ucd.GCB_V || cur == ucd.GCB_T): // GB7
			brk = false
		case (prev == ucd.GCB_LVT || prev == ucd.GCB_T) && cur == ucd.GCB_T: // GB8
			brk = false
		case cur == ucd.GCB_Extend || cur == ucd.GCB_ZWJ: // GB9
			brk = false
		case cur == ucd.GCB_SpacingMark: // GB9a
			brk = false
		case prev == ucd.GCB_Prepend: // GB9b
			brk = false
		case conj == 2 && curIncb == ucd.InCB_Consonant: // GB9c
			brk = false
		case zwjEmoji && curPict: // GB11
			brk = false
		case prev == ucd.GCB_Regional_Indicator && cur == ucd.GCB_Regional_Indicator && ri%2 == 1: // GB12, GB13
			brk = false
		}
		if brk {
			dst = append(dst, i)
		}

		// Advance the state past character i.
		zwjEmoji = cur == ucd.GCB_ZWJ && emoji
		switch {
		case curPict:
			emoji = true
		case cur == ucd.GCB_Extend:
			// ExtPict Extend* stays open.
		default:
			emoji = false
		}
		if cur == ucd.GCB_Regional_Indicator {
			ri++
		} else {
			ri = 0
		}
		switch curIncb {
		case ucd.InCB_Consonant:
			conj = 1
		case ucd.InCB_Linker:
			if conj >= 1 {
				conj = 2
			}
		case ucd.InCB_Extend:
		default:
			conj = 0
		}
		prev = cur
	}
	return append(dst, n)
}
