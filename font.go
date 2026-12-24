package onefont

import (
	"fmt"
	"recursiveai.org/go/onefont/internal/otlayout"
	"slices"
	"sync"
	"sync/atomic"
)

// Tag is an OpenType table tag: four ASCII bytes compared exactly.
type Tag uint32

// MakeTag returns the tag spelled by s. A string shorter than four bytes is
// padded with spaces, as OpenType does; bytes after the fourth are silently
// dropped, and bytes that are not printable ASCII make a tag no font has.
// Use [ParseTag] to reject such input.
func MakeTag(s string) Tag {
	var t uint32
	for i := range 4 {
		c := byte(' ')
		if i < len(s) {
			c = s[i]
		}
		t = t<<8 | uint32(c)
	}
	return Tag(t)
}

// ParseTag returns the tag spelled by s: one to four printable ASCII
// characters (U+0020 to U+007E), padded with spaces to four as OpenType does.
// Any other string gives an error that wraps [ErrInvalidArgument].
func ParseTag(s string) (Tag, error) {
	if len(s) == 0 || len(s) > 4 {
		return 0, fmt.Errorf("%w: tag %q is not 1 to 4 characters", ErrInvalidArgument, s)
	}
	for i := range len(s) {
		if s[i] < 0x20 || s[i] > 0x7E {
			return 0, fmt.Errorf("%w: tag %q has a character outside printable ASCII", ErrInvalidArgument, s)
		}
	}
	return MakeTag(s), nil
}

// String returns the four-character spelling of the tag.
func (t Tag) String() string {
	return string([]byte{byte(t >> 24), byte(t >> 16), byte(t >> 8), byte(t)})
}

// Table tags this package reads, plus the ones a shaper reads through Table.
const (
	TagHead Tag = 'h'<<24 | 'e'<<16 | 'a'<<8 | 'd'
	TagHhea Tag = 'h'<<24 | 'h'<<16 | 'e'<<8 | 'a'
	TagHmtx Tag = 'h'<<24 | 'm'<<16 | 't'<<8 | 'x'
	TagMaxp Tag = 'm'<<24 | 'a'<<16 | 'x'<<8 | 'p'
	TagOS2  Tag = 'O'<<24 | 'S'<<16 | '/'<<8 | '2'
	TagName Tag = 'n'<<24 | 'a'<<16 | 'm'<<8 | 'e'
	TagPost Tag = 'p'<<24 | 'o'<<16 | 's'<<8 | 't'
	TagCmap Tag = 'c'<<24 | 'm'<<16 | 'a'<<8 | 'p'
	TagKern Tag = 'k'<<24 | 'e'<<16 | 'r'<<8 | 'n'
	TagGlyf Tag = 'g'<<24 | 'l'<<16 | 'y'<<8 | 'f'
	TagLoca Tag = 'l'<<24 | 'o'<<16 | 'c'<<8 | 'a'
	TagCFF  Tag = 'C'<<24 | 'F'<<16 | 'F'<<8 | ' '
	TagCFF2 Tag = 'C'<<24 | 'F'<<16 | 'F'<<8 | '2'
	TagGDEF Tag = 'G'<<24 | 'D'<<16 | 'E'<<8 | 'F'
	TagGSUB Tag = 'G'<<24 | 'S'<<16 | 'U'<<8 | 'B'
	TagGPOS Tag = 'G'<<24 | 'P'<<16 | 'O'<<8 | 'S'
	TagFvar Tag = 'f'<<24 | 'v'<<16 | 'a'<<8 | 'r'
)

// GlyphID indexes a glyph in a face. Glyph 0 is the font's .notdef glyph.
type GlyphID uint16

// OutlineFormat says how a face stores glyph outlines.
type OutlineFormat uint8

// Outline formats.
const (
	OutlineNone     OutlineFormat = iota // no glyf, CFF or CFF2 table
	OutlineTrueType                      // glyf and loca: quadratic curves
	OutlineCFF                           // CFF table: cubic curves
	OutlineCFF2                          // CFF2 table: cubic curves, variable
)

// String names the format as "none", "truetype", "cff" or "cff2".
func (o OutlineFormat) String() string {
	switch o {
	case OutlineTrueType:
		return "truetype"
	case OutlineCFF:
		return "cff"
	case OutlineCFF2:
		return "cff2"
	}
	return "none"
}

type tableRecord struct {
	tag      Tag
	off, len int
}

// head.unitsPerEm range the specification allows.
const (
	minUnitsPerEm = 16
	maxUnitsPerEm = 16384
)

// Face is one font of a file: a view over the caller's bytes. Table data is
// never copied; the caller must not modify the bytes while the Face is in
// use. A Face is immutable after Parse, so any number of goroutines may call
// its methods at once.
type Face struct {
	data []byte
	dir  []tableRecord // sorted by tag, first of duplicate tags kept

	head, hhea, hmtx, maxp, os2, name, post []byte
	glyf, loca, cffData, cff2Data           []byte

	upem        int
	numGlyphs   int
	numHMetrics int
	locaLong    bool
	format      OutlineFormat

	cmap      cmapTable
	cmapCache atomic.Pointer[cmapPages]
	cmapCold  atomic.Uint32 // lookups made before cmapCache exists
	kern      []kernSubtable

	varOnce varState

	cffOnce sync.Once
	cff     *cffFont
	cffErr  error

	scratch sync.Pool // *outlineScratch, reused between Outline calls

	boxes atomic.Pointer[glyphCache] // glyph boxes shaping read from outlines

	colrOnce sync.Once
	colr     *colrTable
	cpalOnce sync.Once
	cpal     *cpalTable

	morxOnce sync.Once
	morx     *otlayout.Morx
	featOnce sync.Once
	feat     []featDefaults

	strikeOnce sync.Once
	strikeList []BitmapStrike
}

// DefaultMaxFileSize is the size of font data [Parse] accepts unless
// [WithMaxFileSize] says otherwise: 1 GiB, enough for the largest installed
// colour emoji and CJK collections. Web fonts have their own, smaller limit
// ([WithMaxFontSize] for [UnwrapWebFont], 64 MiB by default).
const DefaultMaxFileSize = 1 << 30

type options struct{ face, maxSize int }

// Option configures Parse.
type Option func(*options)

// WithFace selects the face of a TrueType Collection by index. The default
// is 0. A plain font file has one face, index 0.
func WithFace(index int) Option { return func(o *options) { o.face = index } }

// WithMaxFileSize makes [Parse] refuse font data longer than n bytes with an
// error wrapping [ErrLimit]. The default is [DefaultMaxFileSize]; a host that
// parses untrusted fonts passes something smaller (64 MiB is the web font
// default). A value of 0 or less means the default.
func WithMaxFileSize(n int) Option { return func(o *options) { o.maxSize = n } }

// Parse reads one face from font data: a TrueType or OpenType font (TrueType
// or CFF outlines), or a TrueType Collection when WithFace picks a member.
//
// Parse reads the table directory and the small header tables (head, maxp,
// hhea, cmap's subtable index) and checks that every table lies inside
// data. Everything else is read when asked for. The Face keeps data; it does
// not copy it.
//
// Errors wrap ErrLimit (data over the size limit), ErrInvalidFont, ErrUnsupportedFormat (a WOFF or WOFF2 file: see UnwrapWebFont) or
// ErrFaceIndex. Parse never panics on any input.
func Parse(data []byte, opts ...Option) (*Face, error) {
	var o options
	for _, fn := range opts {
		fn(&o)
	}
	if o.maxSize <= 0 {
		o.maxSize = DefaultMaxFileSize
	}
	if len(data) > o.maxSize {
		return nil, fmt.Errorf("%w: font data of %d bytes is longer than %d", ErrLimit, len(data), o.maxSize)
	}
	base, err := faceOffset(data, o.face)
	if err != nil {
		return nil, err
	}
	f := &Face{data: data}
	if err := f.readDirectory(base); err != nil {
		return nil, err
	}
	if err := f.readCore(); err != nil {
		return nil, err
	}
	return f, nil
}

// NumFaces returns how many faces data holds: the font count of a TrueType
// Collection, or 1 for a single font. It reads only the file header.
func NumFaces(data []byte) (int, error) {
	if len(data) < 12 {
		return 0, invalid("sfnt", "file shorter than a header")
	}
	if u32(data, 0) == ttcTag {
		n := u32(data, 8)
		if n < 1 || !have(data, 12, 4*n) {
			return 0, invalid("ttc", "face offsets outside the file")
		}
		return n, nil
	}
	if err := checkSfntVersion(data); err != nil {
		return 0, err
	}
	return 1, nil
}

const ttcTag = 't'<<24 | 't'<<16 | 'c'<<8 | 'f'

func checkSfntVersion(data []byte) error {
	switch u32(data, 0) {
	case 0x00010000, 'O'<<24 | 'T'<<16 | 'T'<<8 | 'O', 't'<<24 | 'r'<<16 | 'u'<<8 | 'e':
		return nil
	case 'w'<<24 | 'O'<<16 | 'F'<<8 | 'F', 'w'<<24 | 'O'<<16 | 'F'<<8 | '2':
		return unsupported("sfnt", "Parse does not read WOFF containers; call UnwrapWebFont first")
	case 't'<<24 | 'y'<<16 | 'p'<<8 | '1':
		return unsupported("sfnt", "Type 1 sfnt wrapper")
	}
	return invalid("sfnt", "unknown sfnt version")
}

// faceOffset returns where face index's offset table starts.
func faceOffset(data []byte, index int) (int, error) {
	if len(data) < 12 {
		return 0, invalid("sfnt", "file shorter than a table directory header")
	}
	if u32(data, 0) != ttcTag {
		if err := checkSfntVersion(data); err != nil {
			return 0, err
		}
		if index != 0 {
			return 0, &FontError{Err: ErrFaceIndex, Table: "sfnt", Detail: "a single font has only face 0"}
		}
		return 0, nil
	}
	// TTC header: tag, major and minor version, numFonts, then one offset per font.
	n := u32(data, 8)
	if n < 1 || !have(data, 12, 4*n) {
		return 0, invalid("ttc", "face offsets outside the file")
	}
	if index < 0 || index >= n {
		return 0, &FontError{Err: ErrFaceIndex, Table: "ttc", Detail: "collection has fewer faces"}
	}
	off := u32(data, 12+4*index)
	if !have(data, off, 12) {
		return 0, invalid("ttc", "face offset outside the file")
	}
	if err := checkSfntVersion(data[off:]); err != nil {
		return 0, err
	}
	return off, nil
}

func cmpTag(r tableRecord, t Tag) int {
	switch {
	case r.tag < t:
		return -1
	case r.tag > t:
		return 1
	}
	return 0
}

func (f *Face) readDirectory(base int) error {
	n := u16(f.data, base+4)
	if n == 0 || !have(f.data, base+12, 16*n) {
		return invalid("sfnt", "table directory outside the file")
	}
	dir := make([]tableRecord, 0, n)
	for i := range n {
		r := base + 12 + 16*i
		rec := tableRecord{tag: Tag(u32(f.data, r)), off: u32(f.data, r+8), len: u32(f.data, r+12)}
		if !have(f.data, rec.off, rec.len) {
			return invalid(rec.tag.String(), "table lies outside the file")
		}
		dir = append(dir, rec)
	}
	// Lookups binary-search the directory. Fonts should list tags in order but
	// need not, so sort; a stable sort keeps the first of any duplicate.
	slices.SortStableFunc(dir, func(a, b tableRecord) int { return cmpTag(a, b.tag) })
	f.dir = slices.CompactFunc(dir, func(a, b tableRecord) bool { return a.tag == b.tag })
	return nil
}

// Table returns the raw bytes of a table, or nil when the font has none. The
// slice aliases the font data; do not modify it. A table that is present but
// empty returns a non-nil empty slice.
func (f *Face) Table(t Tag) []byte {
	i, ok := slices.BinarySearchFunc(f.dir, t, cmpTag)
	if !ok {
		return nil
	}
	r := f.dir[i]
	return f.data[r.off : r.off+r.len : r.off+r.len]
}

// HasTable reports whether the table directory lists t.
func (f *Face) HasTable(t Tag) bool {
	_, ok := slices.BinarySearchFunc(f.dir, t, cmpTag)
	return ok
}

// Tags returns the face's table tags in ascending order.
func (f *Face) Tags() []Tag {
	out := make([]Tag, len(f.dir))
	for i, r := range f.dir {
		out[i] = r.tag
	}
	return out
}

// readCore reads the header tables every other method relies on.
func (f *Face) readCore() error {
	f.head = f.Table(TagHead)
	f.maxp = f.Table(TagMaxp)
	if len(f.head) < 54 {
		return invalid("head", "missing or shorter than 54 bytes")
	}
	if len(f.maxp) < 6 {
		return invalid("maxp", "missing or shorter than 6 bytes")
	}
	f.upem = u16(f.head, 18)
	if f.upem < minUnitsPerEm || f.upem > maxUnitsPerEm {
		return invalid("head", "unitsPerEm outside 16 to 16384")
	}
	switch u16(f.head, 50) { // indexToLocFormat
	case 0:
	case 1:
		f.locaLong = true
	default:
		return invalid("head", "indexToLocFormat is neither 0 nor 1")
	}
	f.numGlyphs = u16(f.maxp, 4)
	f.hhea = f.Table(TagHhea)
	f.hmtx = f.Table(TagHmtx)
	if len(f.hhea) >= 36 {
		f.numHMetrics = u16(f.hhea, 34)
	}
	f.os2 = f.Table(TagOS2)
	f.name = f.Table(TagName)
	f.post = f.Table(TagPost)
	f.glyf = f.Table(TagGlyf)
	f.loca = f.Table(TagLoca)
	f.cffData = f.Table(TagCFF)
	f.cff2Data = f.Table(TagCFF2)
	switch {
	case f.glyf != nil:
		f.format = OutlineTrueType
	case f.cffData != nil:
		f.format = OutlineCFF
	case f.cff2Data != nil:
		f.format = OutlineCFF2
	}
	f.readCmap()
	f.readKern()
	return nil
}

// UnitsPerEm returns head.unitsPerEm, between 16 and 16384.
func (f *Face) UnitsPerEm() int32 { return int32(f.upem) }

// NumGlyphs returns maxp.numGlyphs.
func (f *Face) NumGlyphs() int { return f.numGlyphs }

// HasOutlines reports whether the face has an outline table (glyf, CFF or
// CFF2). A face without one, such as Noto Color Emoji as Linux distributions
// ship it (CBDT only) or an sbix-only or SVG-only font, parses and shapes
// like any other, has metrics and advances, and gives every glyph an empty
// outline; its pictures are read with [Face.Colors], [Face.BitmapAt] and
// [Face.SVGDocument].
func (f *Face) HasOutlines() bool { return f.format != OutlineNone }

// OutlineFormat reports whether the face has TrueType, CFF or CFF2 outlines.
func (f *Face) OutlineFormat() OutlineFormat { return f.format }

// morxTable returns the parsed morx table of a face that shapes through it,
// which is every face with a readable one, GSUB or not: fonts that carry both
// are Apple's, and on them CoreText follows morx (observed on macOS).
func (f *Face) morxTable() *otlayout.Morx {
	f.morxOnce.Do(func() {
		f.morx = otlayout.ParseMorx(f.Table(TagMorx))
	})
	return f.morx
}
