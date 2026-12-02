package onefont

import (
	"errors"
	"testing"

	"recursiveai.org/go/onefont/internal/bidi"
	"recursiveai.org/go/onefont/internal/fonttest"
)

func TestParseTag(t *testing.T) {
	if tag, err := ParseTag("wg"); err != nil || tag != MakeTag("wg  ") {
		t.Errorf("ParseTag(wg) = %v, %v", tag, err)
	}
	for _, bad := range []string{"", "wghtx", "w\u00e9", "a\x00"} {
		if _, err := ParseTag(bad); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("ParseTag(%q) = %v, want ErrInvalidArgument", bad, err)
		}
	}
}

func TestFeatureStringRoundTrip(t *testing.T) {
	for _, s := range []string{"liga", "-kern", "salt=2", "aalt=7"} {
		f, err := ParseFeature(s)
		if err != nil {
			t.Fatal(err)
		}
		if got := f.String(); got != s {
			t.Errorf("Feature(%q).String() = %q", s, got)
		}
	}
	if got := (Feature{Tag: MakeTag("ss1"), Value: 1}).String(); got != "ss1" {
		t.Errorf("padded tag: %q", got)
	}
}

// The public bidi constants mirror the internal ones the resolver uses.
func TestBidiConstantsMatchInternal(t *testing.T) {
	if BidiRemoved != BidiLevel(bidi.Removed) {
		t.Errorf("BidiRemoved = %d, internal %d", BidiRemoved, bidi.Removed)
	}
	var b Bidi
	b.Resolve("a\u202bb\u202c", DirectionAuto)
	if lv := b.Levels(); lv[1] != BidiRemoved || BidiRemoved.RTL() || !BidiLevel(1).RTL() || BidiLevel(2).RTL() {
		t.Errorf("levels %v", lv)
	}
}

func TestDirectionString(t *testing.T) {
	for d, want := range map[Direction]string{DirectionAuto: "auto", DirectionLTR: "ltr", DirectionRTL: "rtl"} {
		if d.String() != want {
			t.Errorf("%d: %q", d, d.String())
		}
	}
}

func TestInstanceIsFont(t *testing.T) {
	// Both kinds of font answer the shared methods the same way where the
	// design does not matter.
	f := mustParse(t, fonttest.VariableTrueType(true))
	in, err := f.InstanceNamed("Bold")
	if err != nil {
		t.Fatal(err)
	}
	for _, font := range []Font{f, in} {
		if font.GlyphIndex('A') != 1 || font.NumGlyphs() != f.NumGlyphs() || font.UnitsPerEm() != f.UnitsPerEm() {
			t.Errorf("%T disagrees with its face", font)
		}
	}
}
