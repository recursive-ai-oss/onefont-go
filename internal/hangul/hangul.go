// Package hangul is the shaper for Hangul. It follows the Unicode Standard
// section 3.12 (conjoining jamo behaviour) and Microsoft's "Developing
// OpenType Fonts for Hangul Script".
//
// A syllable is a leading consonant (choseong), a vowel (jungseong) and an
// optional trailing consonant (jongseong), written as conjoining jamo, as a
// precomposed syllable (U+AC00 to U+D7A3), or as a precomposed LV syllable
// followed by a trailing consonant. The shaper picks the form the face can
// show:
//
//   - If the face has a glyph for the precomposed syllable the jamo spell,
//     that glyph is used.
//   - Otherwise the syllable is shown as jamo, each one selected by the
//     feature of its role: ljmo for the leading consonant, vjmo for the
//     vowel and tjmo for the trailing consonant. A precomposed syllable the
//     face lacks is first taken apart into its jamo.
//
// The characters of a syllable share one cluster. Characters outside a
// syllable (a leading consonant with no vowel after it, a second vowel, a
// stray trailing consonant) are shown as they are, with no jamo feature.
//
// The tone marks U+302E and U+302F are written after their syllable but
// drawn before it: the shaper moves the mark in front of the syllable it
// follows, into the syllable's cluster. A tone mark that follows anything
// else stays where it is and gets a dotted circle after it, when the face
// has one.
package hangul

import (
	"slices"

	"recursiveai.org/go/onefont/internal/otlayout"
	"recursiveai.org/go/onefont/internal/shapeprep"
	"recursiveai.org/go/onefont/internal/shaping"
)

// Jamo roles within a syllable that is shown as jamo.
const (
	roleNone uint8 = iota
	roleL
	roleV
	roleT
)

var jamoTags = [...]otlayout.Tag{otlayout.TagOf("ljmo"), otlayout.TagOf("vjmo"), otlayout.TagOf("tjmo")}

// Syllable block constants (Unicode section 3.12).
const (
	sBase  = 0xAC00
	lBase  = 0x1100
	vBase  = 0x1161
	tBase  = 0x11A7
	tCount = 28
	nCount = 21 * tCount
	sCount = 19 * nCount
)

// isL, isV and isT report conjoining jamo of each role, including the
// archaic and extended blocks and the filler characters.
func isL(r rune) bool { return (r >= 0x1100 && r <= 0x115F) || (r >= 0xA960 && r <= 0xA97C) }
func isV(r rune) bool { return (r >= 0x1160 && r <= 0x11A7) || (r >= 0xD7B0 && r <= 0xD7C6) }
func isT(r rune) bool { return (r >= 0x11A8 && r <= 0x11FF) || (r >= 0xD7CB && r <= 0xD7FB) }

func isSyllable(r rune) bool { return r >= sBase && r < sBase+sCount }

// Shaper shapes Hangul.
type Shaper struct {
	shaping.Base
	runes []rune
	src   []int32
	role  []uint8

	// The last syllable emitted spans s.runes[sylStart:sylEnd]; a tone mark
	// moves in front of it only if nothing was emitted after it.
	sylStart, sylEnd int
}

// New returns a Hangul shaper.
func New() shaping.Shaper { return &Shaper{} }

// Features adds the default horizontal features and the three jamo features,
// which stay off except on the jamo of an uncomposed syllable.
func (s *Shaper) Features(pb *otlayout.PlanBuilder, c *shaping.Context) {
	pb.AddDefaultFeatures(c.Dir)
	for _, t := range jamoTags {
		pb.AddFeature(t, otlayout.FeaturePerGlyph, 0)
	}
}

// Prepare composes or decomposes every syllable for the face and records
// the role of each jamo that stays.
func (s *Shaper) Prepare(c *shaping.Context, t *shaping.Text) {
	in, isrc := t.Runes, t.Src
	s.runes, s.src, s.role = s.runes[:0], s.src[:0], s.role[:0]
	covers := c.Covers
	if covers == nil {
		covers = func(rune) bool { return true }
	}
	s.sylStart, s.sylEnd = 0, 0
	for i := 0; i < len(in); {
		r := in[i]
		from := len(s.runes)
		switch {
		case r == toneDot || r == toneDoubleDot:
			s.toneMark(covers, r, isrc[i])
			i++
			continue
		case isL(r) && i+1 < len(in) && isV(in[i+1]):
			n := 2
			if i+2 < len(in) && isT(in[i+2]) {
				n = 3
			}
			s.jamoSyllable(covers, in[i:i+n], isrc[i])
			i += n
		case isSyllable(r):
			i += s.precomposed(covers, in[i:], isrc[i:])
		default:
			s.emit(r, isrc[i], roleNone)
			i++
			continue
		}
		s.sylStart, s.sylEnd = from, len(s.runes)
	}
	t.Runes, s.runes = s.runes, t.Runes
	t.Src, s.src = s.src, t.Src
}

// The Hangul tone marks (Unicode section 3.12 lists them with the jamo).
const (
	toneDot       = 0x302E
	toneDoubleDot = 0x302F
	dottedCircle  = 0x25CC
)

// toneMark places a tone mark: in front of the syllable just before it, or
// after a dotted circle base of its own when no syllable is there.
func (s *Shaper) toneMark(covers func(rune) bool, r rune, src int32) {
	n := len(s.runes)
	if s.sylEnd == n && s.sylStart < n {
		i := s.sylStart
		s.runes = slices.Insert(s.runes, i, r)
		s.src = slices.Insert(s.src, i, s.src[i])
		s.role = slices.Insert(s.role, i, roleNone)
		s.sylStart, s.sylEnd = 0, 0
		return
	}
	// Without a syllable the mark is drawn before the circle that stands in
	// for its base, so the mark comes first. Like any mark it joins the
	// cluster of what the text had before it, which after an earlier tone
	// mark is that mark's syllable.
	if n > 0 {
		src = s.src[n-1]
	}
	s.emit(r, src, roleNone)
	if covers(dottedCircle) {
		s.emit(dottedCircle, src, roleNone)
	}
	s.sylStart, s.sylEnd = 0, 0
}

func (s *Shaper) emit(r rune, src int32, role uint8) {
	s.runes = append(s.runes, r)
	s.src = append(s.src, src)
	s.role = append(s.role, role)
}

// jamoSyllable handles L V [T] spelled as jamo: it composes when every jamo
// is a modern one and the face has the syllable, and otherwise keeps the jamo
// with their roles.
func (s *Shaper) jamoSyllable(covers func(rune) bool, j []rune, src int32) {
	l, v := j[0], j[1]
	if l >= lBase && l < lBase+19 && v >= vBase && v < vBase+21 {
		syl := rune(sBase + (int(l-lBase)*21+int(v-vBase))*tCount)
		if len(j) == 3 {
			if j[2] > tBase && j[2] < tBase+tCount {
				syl += j[2] - tBase
			} else {
				syl = 0
			}
		}
		if syl != 0 && covers(syl) {
			s.emit(syl, src, roleNone)
			return
		}
	}
	for k, r := range j {
		s.emit(r, src, roleL+uint8(k))
	}
}

// precomposed handles a precomposed syllable at in[0] and returns how many
// characters it consumed.
func (s *Shaper) precomposed(covers func(rune) bool, in []rune, src []int32) int {
	r := in[0]
	lv := (r-sBase)%tCount == 0
	if lv && len(in) > 1 && isT(in[1]) {
		// LV plus a trailing consonant: one LVT glyph if the face has it,
		// otherwise the whole syllable as jamo (or the pieces of the LV).
		t := in[1]
		if t > tBase && t < tBase+tCount {
			if comp, ok := shapeprep.ComposePair(r, t); ok && covers(comp) {
				s.emit(comp, src[0], roleNone)
				return 2
			}
		}
		if covers(r) {
			if l, v, ok := splitSyllable(r); ok && covers(l) && covers(v) && covers(t) {
				s.emit(l, src[0], roleL)
				s.emit(v, src[0], roleV)
				s.emit(t, src[0], roleT)
				return 2
			}
			s.emit(r, src[0], roleNone)
			return 1
		}
	}
	if !covers(r) {
		if l, v, ok := splitSyllable(r); ok && covers(l) && covers(v) {
			s.emit(l, src[0], roleL)
			s.emit(v, src[0], roleV)
			if tr := r - sBase; tr%tCount != 0 {
				if t := tBase + tr%tCount; covers(t) {
					s.emit(t, src[0], roleT)
					return 1
				}
			}
			return 1
		}
	}
	s.emit(r, src[0], roleNone)
	return 1
}

// splitSyllable returns the leading and vowel jamo of a precomposed
// syllable.
func splitSyllable(r rune) (l, v rune, ok bool) {
	if !isSyllable(r) {
		return 0, 0, false
	}
	si := int(r - sBase)
	return lBase + rune(si/nCount), vBase + rune(si%nCount/tCount), true
}

// Setup turns on the feature of each jamo's role.
func (s *Shaper) Setup(c *shaping.Context, plan *otlayout.Plan, b *otlayout.Buffer) {
	if len(s.role) != b.Len() {
		return
	}
	var masks [3]uint32
	for i, tag := range jamoTags {
		if off(c, tag) {
			continue
		}
		if m, _, ok := plan.FeatureMask(tag); ok {
			masks[i] = m
		}
	}
	for i, role := range s.role {
		if role != roleNone {
			b.Mask[i] |= masks[role-roleL]
		}
	}
}

// off reports whether the caller's last setting of tag turned it off.
func off(c *shaping.Context, tag otlayout.Tag) bool {
	o := false
	for _, f := range c.Features {
		if f.Tag == tag {
			o = f.Value == 0
		}
	}
	return o
}
