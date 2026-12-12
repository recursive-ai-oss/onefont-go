package otlayout

import (
	"strings"
	"testing"
)

func TestScriptTags(t *testing.T) {
	cases := map[string][]string{
		"Latn": {"latn"}, "Deva": {"dev2", "deva"}, "Hira": {"kana"}, "Laoo": {"lao "},
		"Zyyy": nil, "hebr": {"hebr"}, "Hani": {"hani"}, "": nil, "Latin": nil,
	}
	for in, want := range cases {
		var got []string
		for _, tg := range ScriptTags(in) {
			got = append(got, tg.String())
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("ScriptTags(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLanguageTags(t *testing.T) {
	cases := map[string][]string{
		"en": {"ENG "}, "EN-us": {"ENG "}, "tr": {"TRK "}, "ro": {"ROM "}, "mo": {"MOL "},
		"zh": {"ZHS "}, "zh-CN": {"ZHS "}, "zh-Hans": {"ZHS "}, "zh-Hant": {"ZHT "}, "zh-TW": {"ZHT "},
		"zh-HK": {"ZHH ", "ZHT "}, "zh_Hant_HK": {"ZHH ", "ZHT "}, "ja": {"JAN "}, "ko": {"KOR "},
		"tuv": {"TUV "}, "xx": nil, "": nil, "und": nil, "en-x-hbot-abcd": {"ABCD"}, "x-hbot-ab": {"AB  "},
	}
	for in, want := range cases {
		var got []string
		for _, tg := range LanguageTags(in) {
			got = append(got, tg.String())
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("LanguageTags(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseFeature(t *testing.T) {
	ok := map[string]Feature{
		"liga": {TagOf("liga"), 1}, "+liga": {TagOf("liga"), 1}, "-liga": {TagOf("liga"), 0},
		"kern=0": {TagOf("kern"), 0}, "aalt=2": {TagOf("aalt"), 2}, "ss01": {TagOf("ss01"), 1},
		"smcp=on": {TagOf("smcp"), 1}, "smcp=off": {TagOf("smcp"), 0}, "abc": {TagOf("abc "), 1},
	}
	for in, want := range ok {
		got, err := ParseFeature(in)
		if err != nil || got != want {
			t.Errorf("ParseFeature(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "+", "toolong", "kern=x", "kern[3:5]", "kern=-1"} {
		if _, err := ParseFeature(in); err == nil {
			t.Errorf("ParseFeature(%q) succeeded", in)
		}
	}
}

// A font's script and language selection follows the registry: the first
// available script tag, then DFLT; the language, else the default system.
func TestSelectScriptAndLanguage(t *testing.T) {
	f := dataFont(t, "NotoSans-Shaping-Subset.ttf", 0)
	gsub := f.layout("GSUB", false)
	if gsub == nil {
		t.Fatal("no GSUB")
	}
	if _, tag, ok := gsub.SelectScript(ScriptTags("Latn")); !ok || tag.String() != "latn" {
		t.Errorf("Latn: %v %v", tag, ok)
	}
	// A script the font lacks falls back through DFLT/dflt/latn.
	if _, _, ok := gsub.SelectScript(ScriptTags("Thai")); !ok {
		t.Error("no fallback script")
	}
}
