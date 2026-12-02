package shapeprep

import "recursiveai.org/go/onefont/internal/ucd"

// UseCat is a character class of the Universal Shaping Engine, from the
// tables of Microsoft's "Creating and supporting OpenType fonts for the
// Universal Shaping Engine": the classes (B, GB, H, ...) and, for those that
// vary by position, the subclasses (VAbv, MPre, ...). Vowels with several
// positions (UIPC combinations such as Top_And_Bottom) take the first of
// pre, above, below, post, because the engine validates clusters on
// decomposed vowels, which have one position.
//
// Hieroglyph classes are not covered: their categories come from data
// outside the UCD.
type UseCat uint8

// USE classes.
const (
	UseRsv   UseCat = iota // unassigned
	UseB                   // BASE
	UseGB                  // BASE_OTHER
	UseN                   // BASE_NUM
	UseS                   // SYM
	UseIND                 // BASE_IND
	UseO                   // OTHER
	UseWJ                  // word joiner
	UseVS                  // VARIATION_SELECTOR
	UseR                   // REPHA
	UseCS                  // CONS_WITH_STACKER
	UseCMAbv               // CONS_MOD_ABOVE
	UseCMBlw               // CONS_MOD_BELOW
	UseH                   // HALANT
	UseHN                  // HALANT_NUM
	UseSUB                 // CONS_SUB
	UseMPre                // CONS_MED_PRE
	UseMAbv                // CONS_MED_ABOVE
	UseMBlw                // CONS_MED_BELOW
	UseMPst                // CONS_MED_POST
	UseVPre                // VOWEL_PRE
	UseVAbv                // VOWEL_ABOVE
	UseVBlw                // VOWEL_BELOW
	UseVPst                // VOWEL_POST
	UseVMPre               // VOWEL_MOD_PRE
	UseVMAbv               // VOWEL_MOD_ABOVE
	UseVMBlw               // VOWEL_MOD_BELOW
	UseVMPst               // VOWEL_MOD_POST
	UseFAbv                // CONS_FINAL_ABOVE
	UseFBlw                // CONS_FINAL_BELOW
	UseFPst                // CONS_FINAL_POST
	UseFM                  // CONS_FINAL_MOD
	UseZWJ
	UseZWNJ
	UseCGJ
	UseRK // reordering killer
	numUse
)

// useLetter maps a class to the byte the patterns use.
func useLetter(c UseCat) byte {
	if c < 26 {
		return 'a' + byte(c)
	}
	return 'A' + byte(c-26)
}

var useNames = func() map[string]string {
	names := map[UseCat]string{
		UseRsv: "Rsv", UseB: "B", UseGB: "GB", UseN: "N", UseS: "S", UseIND: "IND", UseO: "O", UseWJ: "WJ",
		UseVS: "VS", UseR: "R", UseCS: "CS", UseCMAbv: "CMAbv", UseCMBlw: "CMBlw", UseH: "H", UseHN: "HN",
		UseSUB: "SUB", UseMPre: "MPre", UseMAbv: "MAbv", UseMBlw: "MBlw", UseMPst: "MPst", UseVPre: "VPre",
		UseVAbv: "VAbv", UseVBlw: "VBlw", UseVPst: "VPst", UseVMPre: "VMPre", UseVMAbv: "VMAbv",
		UseVMBlw: "VMBlw", UseVMPst: "VMPst", UseFAbv: "FAbv", UseFBlw: "FBlw", UseFPst: "FPst", UseFM: "FM",
		UseZWJ: "ZWJ", UseZWNJ: "ZWNJ", UseCGJ: "CGJ", UseRK: "RK",
	}
	m := map[string]string{}
	for c, n := range names {
		m[n] = string(rune(useLetter(c)))
	}
	return m
}()

// UseCategory returns the USE class of r, derived from
// Indic_Syllabic_Category, Indic_Positional_Category and General_Category
// with the derivation table of the document.
func UseCategory(r rune) UseCat {
	switch {
	case r == 0x034F:
		return UseCGJ
	case r == 0x200D:
		return UseZWJ
	case r == 0x200C:
		return UseZWNJ
	case r >= 0xFE00 && r <= 0xFE0F:
		return UseVS
	case r == 0x2060:
		return UseWJ
	case r == 0x2015 || r == 0x2022 || (r >= 0x25FB && r <= 0x25FE):
		return UseGB
	case r == 0x25CC:
		return UseGB
	}
	gc := ucd.GeneralCategoryOf(r)
	if gc == ucd.GC_Cn {
		return UseRsv
	}
	lo := gc == ucd.GC_Lo
	pos := positionOf(ucd.IndicPositionalCategoryOf(r))
	switch ucd.IndicSyllabicCategoryOf(r) {
	case ucd.InSC_Number:
		return UseB
	case ucd.InSC_Avagraha, ucd.InSC_Bindu:
		if lo {
			return UseB
		}
		if ucd.IndicSyllabicCategoryOf(r) == ucd.InSC_Bindu {
			return vowelMod(pos)
		}
	case ucd.InSC_Consonant, ucd.InSC_Consonant_Head_Letter, ucd.InSC_Tone_Letter, ucd.InSC_Vowel_Independent:
		return UseB
	case ucd.InSC_Consonant_Final:
		if lo {
			return UseB
		}
		return consFinal(pos)
	case ucd.InSC_Consonant_Succeeding_Repha:
		return consFinal(pos)
	case ucd.InSC_Consonant_Medial:
		if lo {
			return UseB
		}
		return consMedial(pos)
	case ucd.InSC_Consonant_Subjoined:
		if lo {
			return UseB
		}
		return UseSUB
	case ucd.InSC_Vowel, ucd.InSC_Vowel_Dependent:
		if lo {
			return UseB
		}
		return vowel(pos)
	case ucd.InSC_Pure_Killer:
		return vowel(pos)
	case ucd.InSC_Nukta, ucd.InSC_Gemination_Mark, ucd.InSC_Consonant_Killer:
		return consMod(pos)
	case ucd.InSC_Consonant_With_Stacker:
		return UseCS
	case ucd.InSC_Consonant_Preceding_Repha, ucd.InSC_Consonant_Prefixed:
		return UseR
	case ucd.InSC_Virama, ucd.InSC_Invisible_Stacker:
		return UseH
	case ucd.InSC_Number_Joiner:
		return UseHN
	case ucd.InSC_Brahmi_Joining_Number:
		return UseN
	case ucd.InSC_Syllable_Modifier:
		return UseFM
	case ucd.InSC_Visarga, ucd.InSC_Tone_Mark, ucd.InSC_Cantillation_Mark, ucd.InSC_Register_Shifter:
		return vowelMod(pos)
	case ucd.InSC_Reordering_Killer:
		return UseRK
	case ucd.InSC_Consonant_Placeholder:
		return UseGB
	case ucd.InSC_Joiner:
		return UseZWJ
	case ucd.InSC_Non_Joiner:
		return UseZWNJ
	case ucd.InSC_Consonant_Dead, ucd.InSC_Modifying_Letter:
		return UseIND
	}
	switch {
	case gc == ucd.GC_Po && r != 0x104E && r != 0x2022:
		return UseIND
	case (gc == ucd.GC_So && r != 0x25CC) || gc == ucd.GC_Sc:
		return UseS
	}
	return UseO
}

func vowelMod(p Position) UseCat {
	switch p {
	case PosPre:
		return UseVMPre
	case PosBelow:
		return UseVMBlw
	case PosPost:
		return UseVMPst
	}
	return UseVMAbv
}

func vowel(p Position) UseCat {
	switch p {
	case PosPre:
		return UseVPre
	case PosBelow:
		return UseVBlw
	case PosPost:
		return UseVPst
	}
	return UseVAbv
}

func consFinal(p Position) UseCat {
	switch p {
	case PosBelow:
		return UseFBlw
	case PosPost:
		return UseFPst
	}
	return UseFAbv
}

func consMedial(p Position) UseCat {
	switch p {
	case PosPre:
		return UseMPre
	case PosBelow:
		return UseMBlw
	case PosPost:
		return UseMPst
	}
	return UseMAbv
}

func consMod(p Position) UseCat {
	if p == PosBelow {
		return UseCMBlw
	}
	return UseCMAbv
}

// The cluster forms of the USE document, "Cluster validation": the
// independent, standard, virama-terminated, number-joiner-terminated,
// numeral and symbol clusters. ZWJ, ZWNJ and CGJ continue a cluster after
// the base and after a halant, and a ZWNJ or ZWJ may end it. A character the
// forms do not accept starts a cluster of its own: a mark (Mn, Mc) there is
// a broken cluster, as the document's "Defective clusters" says.
const (
	useCM   = `<CMAbv>*<CMBlw>*`
	useBase = `(?:[<R><CS>])?[<B><GB>]<VS>?` + `[<ZWJ><ZWNJ><CGJ>]?`
	useTail = `<MPre>?<MAbv>?<MBlw>?<MPst>?<VPre>*<VAbv>*<VBlw>*<VPst>*<VMPre>*<VMAbv>*<VMBlw>*<VMPst>*` +
		`<FAbv>*<FBlw>*<FPst>*<FM>?`
	useStack = `(?:(?:<H><B><VS>?|<SUB>)` + useCM + `)*`
)

var useGrammar = func() *grammar {
	m := map[string]string{}
	for k, v := range useNames {
		m[k] = v
	}
	endJ := `[<ZWJ><ZWNJ>]?`
	std := useBase + useCM + useStack
	return compile(m,
		[]SyllableKind{KindConsonant, KindConsonant, KindNumber, KindSymbol, KindNonCluster, KindNonCluster, KindBroken},
		[]string{
			std + useTail + endJ,
			std + `(?:<H>|<RK>)` + endJ,
			`<N><VS>?(?:<HN><N><VS>?)*<HN>?`,
			`[<S><GB>]<VS>?<CMAbv>*<CMBlw>*`,
			`[<IND><O><Rsv><WJ>]<VS>?`,
			`<VS>`,
			// A cluster without a base: the marks that follow in the order
			// of a standard cluster share the dotted circle the first one gets.
			`(?:[<R><CS>])?` + useCM + useStack + useTail,
		})
}()

// USEAnalyzer splits text into clusters for the Universal Shaping Engine.
// The zero value is ready to use; it keeps buffers between calls and is not
// safe for concurrent use.
type USEAnalyzer struct {
	// BelowFirst makes vowels below the base come before vowels above it in
	// a cluster. HarfBuzz black-box output shows that order for Chakma and
	// Cham, where a below vowel followed by an above one is one cluster and
	// the reverse starts a new, broken, cluster; other scripts take the
	// document's above-then-below order.
	BelowFirst bool
	letters    []byte
	cats       []UseCat
	sylls      []Syllable
}

// Analyze splits text into USE clusters following Microsoft's USE document
// ("Cluster validation"). Split vowels must already be decomposed (rule:
// "Split vowel handling"). It returns the class of every character and the
// clusters, which tile text; a KindBroken cluster is a single mark with no
// valid base and takes a dotted circle. Results are valid until the next
// call. Clusters are cut at 512 characters.
func (a *USEAnalyzer) Analyze(text []rune) (cats []UseCat, syllables []Syllable) {
	a.letters, a.cats, a.sylls = a.letters[:0], a.cats[:0], a.sylls[:0]
	for _, r := range text {
		c := UseCategory(r)
		if a.BelowFirst {
			switch c {
			case UseVAbv:
				c = UseVBlw
			case UseVBlw:
				c = UseVAbv
			}
		}
		a.letters = append(a.letters, useLetter(c))
		a.cats = append(a.cats, c)
	}
	for i := 0; i < len(text); {
		n, kind := useGrammar.next(a.letters[i:], isMark(text[i]))
		if kind == KindBroken && n == 1 && !isMark(text[i]) {
			kind = KindNonCluster // a lone repha letter or stacker is not a mark
		}
		a.sylls = append(a.sylls, Syllable{i, i + n, kind})
		i += n
	}
	return a.cats, a.sylls
}
