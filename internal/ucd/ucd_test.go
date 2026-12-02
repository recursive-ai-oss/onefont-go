package ucd

import "testing"

func TestLookups(t *testing.T) {
	check := func(name string, got, want int) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %d, want %d", name, got, want)
		}
	}
	check("bidi A", int(BidiClassOf('A')), BC_L)
	check("bidi alef", int(BidiClassOf(0x5D0)), BC_R)
	check("bidi arabic alef", int(BidiClassOf(0x627)), BC_AL)
	check("bidi unassigned in Hebrew block", int(BidiClassOf(0x5FF)), BC_R)
	check("bidi RLI", int(BidiClassOf(0x2067)), BC_RLI)
	check("line break open paren", int(LineBreakOf('(')), LB_OP)
	check("line break hyphen", int(LineBreakOf(0x2010)), LB_HH)
	check("line break CJK ext B unassigned", int(LineBreakOf(0x2FFFD)), LB_ID)
	check("east asian width hiragana", int(EastAsianWidthOf(0x3042)), EA_W)
	check("category Lu", int(GeneralCategoryOf('A')), GC_Lu)
	check("category Pi", int(GeneralCategoryOf(0x201C)), GC_Pi)
	check("category unassigned", int(GeneralCategoryOf(0x378)), GC_Cn)
	check("grapheme ZWJ", int(GraphemeBreakOf(0x200D)), GCB_ZWJ)
	check("word MidNumLet", int(WordBreakOf('.')), WB_MidNumLet)
	check("sentence ATerm", int(SentenceBreakOf('.')), SB_ATerm)
	check("conjunct linker", int(ConjunctBreakOf(0x94D)), InCB_Linker)
	check("conjunct consonant", int(ConjunctBreakOf(0x915)), InCB_Consonant)
	check("script Latin", int(ScriptOf('a')), Script_Latn)
	check("script Arabic", int(ScriptOf(0x627)), Script_Arab)
	check("script unassigned", int(ScriptOf(0x378)), Script_Zzzz)
	check("syllabic virama", int(IndicSyllabicCategoryOf(0x94D)), InSC_Virama)
	check("positional", int(IndicPositionalCategoryOf(0x93F)), InPC_Left)
	check("joining tatweel", int(JoiningTypeOf(0x640)), JT_C)
	check("joining mark", int(JoiningTypeOf(0x64B)), JT_T)
	check("joining group alef", int(JoiningGroupOf(0x627)), JG_Alef)
	check("outside range", int(BidiClassOf(-1)), BC_L)
	check("outside range high", int(LineBreakOf(0x110000)), LB_XX)

	if !ExtendedPictographic(0x1F600) || ExtendedPictographic('a') {
		t.Error("Extended_Pictographic")
	}
	if got := ScriptExtensionsOf(0x951); len(got) < 2 {
		t.Errorf("script extensions of U+0951 = %v", got)
	}
	if got := ScriptExtensionsOf('a'); got != nil {
		t.Errorf("script extensions of a = %v", got)
	}
	if s, ok := ScriptFromCode("Arab"); !ok || s != Script_Arab || s.Code() != "Arab" {
		t.Errorf("ScriptFromCode(Arab) = %v %v", s, ok)
	}
	if b, ok := BracketOf('('); !ok || b.Pair != ')' || !b.Open {
		t.Errorf("BracketOf open paren = %+v %v", b, ok)
	}
	if b, ok := BracketOf(0x232A); !ok || b.Open || b.Pair != 0x2329 {
		t.Errorf("BracketOf(U+232A) = %+v %v", b, ok)
	}
	if _, ok := BracketOf('a'); ok {
		t.Error("a is not a bracket")
	}
	if m, ok := Mirror('<'); !ok || m != '>' {
		t.Errorf("Mirror less-than = %c %v", m, ok)
	}
	if m, ok := Mirror('a'); ok || m != 'a' {
		t.Errorf("Mirror(a) = %c %v", m, ok)
	}
}
