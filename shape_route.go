package onefont

import (
	"recursiveai.org/go/onefont/internal/arabic"
	"recursiveai.org/go/onefont/internal/complexshape"
	"recursiveai.org/go/onefont/internal/hangul"
	"recursiveai.org/go/onefont/internal/indic"
	"recursiveai.org/go/onefont/internal/shaping"
	"recursiveai.org/go/onefont/internal/ucd"
)

// The shaper of each script group. A complex shaper replaces its group's
// line with its own constructor; until then the group is shaped by the
// default shaper.
var (
	newDefaultShaper                     = shaping.NewDefault
	newHebrewShaper  shaping.Constructor = shaping.NewHebrew
	newArabicShaper  shaping.Constructor = arabic.New          // Arabic, Syriac, N'Ko and the other cursive joining scripts
	newIndicShaper   shaping.Constructor = indic.New           // Devanagari to Sinhala
	newUSEShaper     shaping.Constructor = complexshape.NewUSE // Universal Shaping Engine scripts
	newKhmerShaper   shaping.Constructor = complexshape.NewKhmer
	newMyanmarShaper shaping.Constructor = complexshape.NewMyanmar
	newThaiLaoShaper shaping.Constructor = complexshape.NewThaiLao
	newTibetanShaper shaping.Constructor = complexshape.NewTibetan
	newHangulShaper  shaping.Constructor = hangul.New
)

// shaperKind names a shaper slot; slots are small numbers so a root-level
// shaper keeps one instance per slot.
type shaperKind uint8

const (
	kindDefault shaperKind = iota
	kindHebrew
	kindArabic
	kindIndic
	kindUSE
	kindKhmer
	kindMyanmar
	kindThaiLao
	kindTibetan
	kindHangul
	numShaperKinds
)

// shaperConstructors lists the constructor of every slot, in slot order.
func shaperConstructor(k shaperKind) shaping.Constructor {
	switch k {
	case kindHebrew:
		return newHebrewShaper
	case kindArabic:
		return newArabicShaper
	case kindIndic:
		return newIndicShaper
	case kindUSE:
		return newUSEShaper
	case kindKhmer:
		return newKhmerShaper
	case kindMyanmar:
		return newMyanmarShaper
	case kindThaiLao:
		return newThaiLaoShaper
	case kindTibetan:
		return newTibetanShaper
	case kindHangul:
		return newHangulShaper
	}
	return newDefaultShaper
}

// shaperKindOf routes a script to its shaper slot.
func shaperKindOf(s ucd.Script) shaperKind {
	switch s {
	case ucd.Script_Hebr:
		return kindHebrew
	case ucd.Script_Arab, ucd.Script_Syrc, ucd.Script_Nkoo, ucd.Script_Mand, ucd.Script_Mong,
		ucd.Script_Phag, ucd.Script_Mani, ucd.Script_Phlp, ucd.Script_Sogd, ucd.Script_Adlm,
		ucd.Script_Rohg, ucd.Script_Chrs, ucd.Script_Ougr:
		return kindArabic
	case ucd.Script_Deva, ucd.Script_Beng, ucd.Script_Guru, ucd.Script_Gujr, ucd.Script_Orya,
		ucd.Script_Taml, ucd.Script_Telu, ucd.Script_Knda, ucd.Script_Mlym, ucd.Script_Sinh:
		return kindIndic
	case ucd.Script_Khmr:
		return kindKhmer
	case ucd.Script_Mymr:
		return kindMyanmar
	case ucd.Script_Thai, ucd.Script_Laoo:
		return kindThaiLao
	case ucd.Script_Tibt:
		return kindTibetan
	case ucd.Script_Hang:
		return kindHangul
	case ucd.Script_Bali, ucd.Script_Java, ucd.Script_Sund, ucd.Script_Batk, ucd.Script_Bugi,
		ucd.Script_Cham, ucd.Script_Lepc, ucd.Script_Limb, ucd.Script_Rjng, ucd.Script_Tglg,
		ucd.Script_Hano, ucd.Script_Buhd, ucd.Script_Tagb, ucd.Script_Lana, ucd.Script_Talu,
		ucd.Script_Tale, ucd.Script_Tavt, ucd.Script_Kthi, ucd.Script_Sylo, ucd.Script_Saur,
		ucd.Script_Takr, ucd.Script_Shrd, ucd.Script_Sidd, ucd.Script_Tirh, ucd.Script_Newa,
		ucd.Script_Modi, ucd.Script_Mahj, ucd.Script_Khoj, ucd.Script_Sind, ucd.Script_Mult,
		ucd.Script_Gran, ucd.Script_Nand, ucd.Script_Mtei, ucd.Script_Brah, ucd.Script_Cakm,
		ucd.Script_Kali, ucd.Script_Ahom, ucd.Script_Dogr, ucd.Script_Gong, ucd.Script_Gonm,
		ucd.Script_Maka, ucd.Script_Soyo, ucd.Script_Zanb, ucd.Script_Kawi, ucd.Script_Khar,
		ucd.Script_Egyp, ucd.Script_Dupl, ucd.Script_Tutg, ucd.Script_Gukh,
		ucd.Script_Krai, ucd.Script_Sunu, ucd.Script_Diak, ucd.Script_Bhks, ucd.Script_Pauc,
		ucd.Script_Nagm, ucd.Script_Onao, ucd.Script_Tayo,
		// The rest of the Universal Shaping Engine document's script list.
		ucd.Script_Berf, ucd.Script_Cpmn, ucd.Script_Elym, ucd.Script_Gara, ucd.Script_Kits,
		ucd.Script_Marc, ucd.Script_Medf, ucd.Script_Hmnp, ucd.Script_Hmng, ucd.Script_Plrd,
		ucd.Script_Sidt, ucd.Script_Sogo, ucd.Script_Tnsa, ucd.Script_Todr, ucd.Script_Tols,
		ucd.Script_Toto, ucd.Script_Vith, ucd.Script_Wcho, ucd.Script_Yezi, ucd.Script_Tfng:
		return kindUSE
	}
	return kindDefault
}
