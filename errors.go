package onefont

import (
	"errors"
	"fmt"
)

// The four classes of failure a font can cause. Every error returned while
// reading a font wraps exactly one of them, so callers branch with errors.Is.
var (
	// ErrInvalidFont reports bytes that are not a font the specification
	// allows: truncated data, a table outside the file, a field outside its
	// range, or an outline that cannot be decoded.
	ErrInvalidFont = errors.New("onefont: invalid font")

	// ErrUnsupportedFormat reports a well-formed font in a form this package
	// does not read: a WOFF or WOFF2 file (unpack it with [UnwrapWebFont]), a Type 1 sfnt wrapper, or a font
	// with no outline table at all.
	ErrUnsupportedFormat = errors.New("onefont: unsupported font format")

	// ErrFaceIndex reports a face index that the file does not contain. A
	// plain font has face 0 only; a collection has one face per listed font.
	ErrFaceIndex = errors.New("onefont: face index out of range")

	// ErrGlyphID reports a glyph ID at or past the font's glyph count.
	ErrGlyphID = errors.New("onefont: glyph id out of range")
)

// Errors that are not about the font's bytes. Each is wrapped with detail
// where it is returned; match them with errors.Is.
var (
	// ErrLimit reports work that exceeds a fixed limit of the package: a
	// text longer than Shape takes (1 GiB), or a request whose result would
	// outgrow the size limits. Shorter input or fewer glyphs would succeed.
	ErrLimit = errors.New("onefont: limit exceeded")

	// ErrInvalidArgument reports an argument the call cannot use, such as a
	// nil font where a font is needed.
	ErrInvalidArgument = errors.New("onefont: invalid argument")

	// ErrNotFound reports a name that matches nothing, such as a named
	// instance the font does not list.
	ErrNotFound = errors.New("onefont: not found")
)

// FontError describes a failure with the table it happened in. It unwraps to
// one of the Err values above; use errors.As to read Table and Detail.
type FontError struct {
	Err    error  // ErrInvalidFont, ErrUnsupportedFormat, ErrFaceIndex or ErrGlyphID
	Table  string // table or structure being read, such as "glyf"; may be empty
	Detail string // what was wrong
}

// Error implements error.
func (e *FontError) Error() string {
	if e.Table == "" {
		return fmt.Sprintf("%v: %s", e.Err, e.Detail)
	}
	return fmt.Sprintf("%v: %s: %s", e.Err, e.Table, e.Detail)
}

// Unwrap returns Err, the error class, so errors.Is(err, ErrInvalidFont) works.
func (e *FontError) Unwrap() error { return e.Err }

func invalid(table, detail string) error {
	return &FontError{Err: ErrInvalidFont, Table: table, Detail: detail}
}

func unsupported(table, detail string) error {
	return &FontError{Err: ErrUnsupportedFormat, Table: table, Detail: detail}
}
