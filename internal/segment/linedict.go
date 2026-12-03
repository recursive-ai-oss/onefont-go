package segment

import (
	"recursiveai.org/go/onefont/internal/dict"
	"recursiveai.org/go/onefont/internal/ucd"
)

// addDictionaryBreaks adds to the breaks dst[base:] of text the word
// boundaries a dictionary finds inside runs of Thai, Lao, Khmer and Burmese
// letters. UAX #14 gives these characters the class SA and leaves their
// breaks to a dictionary (LB1); without one they stay together as
// alphabetic text. A boundary is added only inside a run of one script, and
// never replaces a break the rules already found.
func (s *Segmenter) addDictionaryBreaks(dst []Break, base int, text []rune) []Break {
	cuts := s.cuts[:0]
	for i := 0; i < len(text); {
		if text[i] < 0x0E00 {
			i++
			continue
		}
		sc := dict.ScriptOf(text[i])
		if sc == dict.None || ucd.LineBreakOf(text[i]) != ucd.LB_SA {
			i++
			continue
		}
		j := i + 1
		for j < len(text) && ucd.LineBreakOf(text[j]) == ucd.LB_SA {
			if dict.ScriptOf(text[j]) != sc {
				break
			}
			j++
		}
		// A run that follows another script's run is a word of its own.
		if i > 0 && ucd.LineBreakOf(text[i-1]) == ucd.LB_SA && dict.ScriptOf(text[i-1]) != dict.None {
			cuts = append(cuts, i)
		}
		k := len(cuts)
		cuts = s.dict.Boundaries(cuts, text[i:j], sc)
		for ; k < len(cuts); k++ {
			cuts[k] += i
		}
		i = j
	}
	s.cuts = cuts
	if len(cuts) == 0 {
		return dst
	}

	// Merge the two increasing lists; a break that exists keeps its flag.
	merged := s.merge[:0]
	b, c := dst[base:], cuts
	for len(b) > 0 || len(c) > 0 {
		switch {
		case len(c) == 0 || (len(b) > 0 && b[0].Pos <= c[0]):
			if len(c) > 0 && b[0].Pos == c[0] {
				c = c[1:]
			}
			merged = append(merged, b[0])
			b = b[1:]
		default:
			merged = append(merged, Break{Pos: c[0]})
			c = c[1:]
		}
	}
	s.merge = merged
	return append(dst[:base], merged...)
}
