package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

func TestFallbackEmojiPresentation(t *testing.T) {
	text, err := Parse(fonttest.TrueType())
	if err != nil {
		t.Fatal(err)
	}
	color, err := Parse(withTables(t, fonttest.TrueType(), fonttest.Table{Tag: "CBDT", Data: make([]byte, 8)}))
	if err != nil {
		t.Fatal(err)
	}
	// Both fonts cover A and the emoji (U+1F600), as a text font and an emoji
	// font both cover a digit.
	plain := NewFallbackChain(text, color)
	emoji := plain.WithEmojiPresentation()
	runs := func(c *FallbackChain, s string) []FontRun { return c.AppendRuns(nil, s) }

	// "A" and a lone emoji follow the first covering font in both chains.
	for _, s := range []string{"A", "\U0001F600"} {
		want := []FontRun{{0, len(s), 0}}
		if got := runs(emoji, s); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", s, got, want)
		}
	}
	// Emoji sequences go to the colour font; the plain chain is unchanged.
	for _, s := range []string{"A\ufe0f", "A\u20e3", "\U0001F600\u200d\U0001F600", "\U0001F600\U0001F3FD", "\U0001F600\U000E0067\U000E007F"} {
		want := []FontRun{{0, len(s), 1}}
		if got := runs(emoji, s); !reflect.DeepEqual(got, want) {
			t.Errorf("%q with emoji presentation: %v, want %v", s, got, want)
		}
		if got := runs(plain, s); got[0].Font != 0 && len(got) == 1 {
			t.Errorf("%q in the plain chain: %v, want font 0", s, got)
		}
	}
	// The text variation selector asks for the text font.
	if got, want := runs(emoji, "A\ufe0e"), []FontRun{{0, 4, 0}}; !reflect.DeepEqual(got, want) {
		t.Errorf("text presentation: %v, want %v", got, want)
	}
	// Without a colour font that covers it, the usual rule applies.
	only := NewFallbackChain(text).WithEmojiPresentation()
	if got, want := runs(only, "A\ufe0f"), []FontRun{{0, 4, 0}}; !reflect.DeepEqual(got, want) {
		t.Errorf("no colour font: %v, want %v", got, want)
	}
	// ShapeText follows the same choice.
	for r, err := range NewShaper().ShapeText("A\ufe0fA", emoji) {
		if err != nil {
			t.Fatal(err)
		}
		if r.Start == 0 && r.Font != 1 {
			t.Errorf("ShapeText chose font %d for the emoji sequence", r.Font)
		}
	}
}
