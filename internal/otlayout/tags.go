package otlayout

import (
	"errors"
	"strconv"
)

// ScriptTags returns the OpenType script tags for an ISO 15924 code, the
// preferred tag first. The Indic scripts and Myanmar list their version-2
// tag ("dev2") before the older one ("deva"). Common, Inherited and unknown
// codes give no tags, so selection falls back to DFLT.
func ScriptTags(iso string) []Tag {
	if len(iso) != 4 {
		return nil
	}
	var l [4]byte
	for i := range 4 {
		c := iso[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		l[i] = c
	}
	code := string(l[:])
	switch code {
	case "zyyy", "zinh", "zzzz", "qaai", "zsym", "zsye", "zxxx", "zmth":
		return nil
	case "hira", "hrkt":
		return []Tag{TagOf("kana")}
	case "laoo":
		return []Tag{TagOf("lao")}
	case "nkoo":
		return []Tag{TagOf("nko")}
	case "deva":
		return []Tag{TagOf("dev2"), TagOf("deva")}
	case "beng":
		return []Tag{TagOf("bng2"), TagOf("beng")}
	case "guru":
		return []Tag{TagOf("gur2"), TagOf("guru")}
	case "gujr":
		return []Tag{TagOf("gjr2"), TagOf("gujr")}
	case "orya":
		return []Tag{TagOf("ory2"), TagOf("orya")}
	case "taml":
		return []Tag{TagOf("tml2"), TagOf("taml")}
	case "telu":
		return []Tag{TagOf("tel2"), TagOf("telu")}
	case "knda":
		return []Tag{TagOf("knd2"), TagOf("knda")}
	case "mlym":
		return []Tag{TagOf("mlm2"), TagOf("mlym")}
	case "mymr":
		return []Tag{TagOf("mym2"), TagOf("mymr")}
	}
	return []Tag{TagOf(code)}
}

// asciiLower folds ASCII letters to lower case.
func asciiLower(s string) string {
	for i := range len(s) {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if b[j] >= 'A' && b[j] <= 'Z' {
					b[j] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

func asciiUpper4(s string) Tag {
	var b [4]byte
	for i := range b {
		b[i] = ' '
		if i < len(s) {
			c := s[i]
			if c >= 'a' && c <= 'z' {
				c -= 'a' - 'A'
			}
			b[i] = c
		}
	}
	return MakeTag(b[0], b[1], b[2], b[3])
}

// LanguageTags maps a BCP 47 language tag to OpenType language system tags,
// best match first, using the OpenType language system registry. An unknown
// two-letter language gives no tags; an unknown ISO 639-3 code becomes its
// upper-case form padded to four bytes. A private-use subtag "x-hbot-xxxx"
// names a tag directly. The empty tag and "und" give none.
func LanguageTags(bcp47 string) []Tag {
	s := asciiLower(bcp47)
	// Split on '-' or '_'.
	var parts [8]string
	n := 0
	start := 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == '-' || s[i] == '_' {
			if i > start && n < len(parts) {
				parts[n] = s[start:i]
				n++
			}
			start = i + 1
		}
	}
	if n == 0 {
		return nil
	}
	// A private-use "x-hbot-<tag>" subtag chooses the tag explicitly.
	for i := 0; i+2 < n; i++ {
		if parts[i] == "x" && parts[i+1] == "hbot" && len(parts[i+2]) <= 4 {
			return []Tag{asciiUpper4(parts[i+2])}
		}
	}
	lang := parts[0]
	if lang == "und" || lang == "x" || lang == "i" {
		return nil
	}
	var script, region string
	for _, p := range parts[1:n] {
		switch {
		case len(p) == 4 && p[0] >= 'a' && p[0] <= 'z' && script == "":
			script = p
		case (len(p) == 2 && p[0] >= 'a') || (len(p) == 3 && p[0] >= '0' && p[0] <= '9'):
			if region == "" {
				region = p
			}
		}
	}
	if lang == "zh" {
		switch {
		case region == "hk" || region == "mo":
			return []Tag{TagOf("ZHH"), TagOf("ZHT")}
		case script == "hant" || region == "tw":
			return []Tag{TagOf("ZHT")}
		}
		return []Tag{TagOf("ZHS")}
	}
	if t, ok := languageTable[lang]; ok {
		out := make([]Tag, 0, 2)
		for i := 0; i < len(t); i += 4 {
			j := min(i+4, len(t))
			out = append(out, TagOf(trimPad(t[i:j])))
		}
		return out
	}
	if len(lang) == 3 {
		return []Tag{asciiUpper4(lang)}
	}
	return nil
}

func trimPad(s string) string {
	for len(s) > 0 && s[len(s)-1] == ' ' {
		s = s[:len(s)-1]
	}
	return s
}

// languageTable maps ISO 639 codes to registered OpenType language system
// tags, written as consecutive four-byte (space padded) entries.
var languageTable = map[string]string{
	"af": "AFK ", "am": "AMH ", "ar": "ARA ", "as": "ASM ", "az": "AZE ", "ba": "BSH ", "be": "BEL ",
	"bg": "BGR ", "bn": "BEN ", "bo": "TIB ", "br": "BRE ", "bs": "BOS ", "ca": "CAT ", "ce": "CHE ",
	"co": "COS ", "cs": "CSY ", "cu": "CSL ", "cv": "CHU ", "cy": "WEL ", "da": "DAN ", "de": "DEU ",
	"dv": "DHV ", "dz": "DZN ", "el": "ELL ", "en": "ENG ", "eo": "NTO ", "es": "ESP ", "et": "ETI ",
	"eu": "EUQ ", "fa": "FAR ", "ff": "FUL ", "fi": "FIN ", "fj": "FJI ", "fo": "FOS ", "fr": "FRA ",
	"fy": "FRI ", "ga": "IRI ", "gd": "GAE ", "gl": "GAL ", "gn": "GUA ", "gu": "GUJ ", "ha": "HAU ",
	"he": "IWR ", "hi": "HIN ", "hr": "HRV ", "ht": "HAI ", "hu": "HUN ", "hy": "HYE ", "id": "IND ",
	"ig": "IBO ", "is": "ISL ", "it": "ITA ", "iu": "INU ", "ja": "JAN ", "jv": "JAV ", "ka": "KAT ",
	"kk": "KAZ ", "kl": "GRN ", "km": "KHM ", "kn": "KAN ", "ko": "KOR ", "ks": "KSH ", "ku": "KUR ",
	"kv": "KOM ", "ky": "KIR ", "la": "LAT ", "lb": "LTZ ", "lo": "LAO ", "lt": "LTH ", "lv": "LVI ",
	"mg": "MLG ", "mi": "MRI ", "mk": "MKD ", "ml": "MLR ", "mn": "MNG ", "mo": "MOL ", "mr": "MAR ",
	"ms": "MLY ", "mt": "MTS ", "my": "BRM ", "nb": "NOR ", "ne": "NEP ", "nl": "NLD ", "nn": "NYN ",
	"no": "NOR ", "oc": "OCI ", "om": "ORO ", "or": "ORI ", "os": "OSS ", "pa": "PAN ", "pl": "PLK ",
	"ps": "PAS ", "pt": "PTG ", "qu": "QUZ ", "rm": "RMS ", "ro": "ROM ", "ru": "RUS ", "sa": "SAN ",
	"sd": "SND ", "se": "NSM ", "si": "SNH ", "sk": "SKY ", "sl": "SLV ", "sm": "SMO ", "so": "SML ",
	"sq": "SQI ", "sr": "SRB ", "sv": "SVE ", "sw": "SWK ", "ta": "TAM ", "te": "TEL ", "tg": "TAJ ",
	"th": "THA ", "ti": "TGY ", "tk": "TKM ", "tl": "TGL ", "tn": "TNA ", "tr": "TRK ", "tt": "TAT ",
	"ug": "UYG ", "uk": "UKR ", "ur": "URD ", "uz": "UZB ", "vi": "VIT ", "wo": "WLF ", "xh": "XHS ",
	"yi": "JII ", "yo": "YBA ", "za": "ZHA ", "zu": "ZUL ",
}

// ParseFeature parses one hb-shape style feature setting: "tag", "+tag",
// "-tag" or "tag=N" (N a decimal number, also "tag=on"/"tag=off"). Ranges
// such as "tag[3:5]" are not supported.
func ParseFeature(s string) (Feature, error) {
	if s == "" {
		return Feature{}, errors.New("otlayout: empty feature")
	}
	value := uint32(1)
	switch s[0] {
	case '+':
		s = s[1:]
	case '-':
		value = 0
		s = s[1:]
	}
	tag := s
	if i := indexByte(s, '='); i >= 0 {
		tag = s[:i]
		v := s[i+1:]
		switch v {
		case "on", "true":
			value = 1
		case "off", "false":
			value = 0
		default:
			n, err := strconv.ParseUint(v, 10, 32)
			if err != nil {
				return Feature{}, errors.New("otlayout: bad feature value " + strconv.Quote(v))
			}
			value = uint32(n)
		}
	}
	if len(tag) == 0 || len(tag) > 4 {
		return Feature{}, errors.New("otlayout: bad feature tag " + strconv.Quote(tag))
	}
	for i := range len(tag) {
		if tag[i] < 0x20 || tag[i] > 0x7e || tag[i] == '[' {
			return Feature{}, errors.New("otlayout: bad feature tag " + strconv.Quote(tag))
		}
	}
	return Feature{Tag: TagOf(tag), Value: value}, nil
}

func indexByte(s string, c byte) int {
	for i := range len(s) {
		if s[i] == c {
			return i
		}
	}
	return -1
}
