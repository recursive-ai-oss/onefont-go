package onefont

import (
	"errors"
	"fmt"
)

// The three classes of failure a font can cause. Every error returned while
// reading a font wraps exactly one of them, so callers branch with errors.Is.
var (
	// ErrInvalidFont reports bytes that are not a font the specification
	// allows: truncated data, a table outside the file, a field outside its
	// range, or an outline that cannot be decoded.
	ErrInvalidFont = errors.New("onefont: invalid font")

	// ErrUnsupportedFormat reports a well-formed font in a form this package
	// does not read: a WOFF or WOFF2 wrapper, a Type 1 sfnt wrapper, or a font
	// with no outline table at all.
	ErrUnsupportedFormat = errors.New("onefont: unsupported font format")

	// ErrFaceIndex reports a face index that the file does not contain. A
	// plain font has face 0 only; a collection has one face per listed font.
	ErrFaceIndex = errors.New("onefont: face index out of range")

	// ErrGlyphID reports a glyph ID at or past the font's glyph count.
	ErrGlyphID = errors.New("onefont: glyph id out of range")
)

// FontError describes a failure with the table it happened in. It unwraps to
// one of the Err values above; use errors.As to read Table and Detail.
type FontError struct {
	Kind   error  // ErrInvalidFont, ErrUnsupportedFormat, ErrFaceIndex or ErrGlyphID
	Table  string // table or structure being read, such as "glyf"; may be empty
	Detail string // what was wrong
}

// Error implements error.
func (e *FontError) Error() string {
	if e.Table == "" {
		return fmt.Sprintf("%v: %s", e.Kind, e.Detail)
	}
	return fmt.Sprintf("%v: %s: %s", e.Kind, e.Table, e.Detail)
}

// Unwrap returns the error class, so errors.Is(err, ErrInvalidFont) works.
func (e *FontError) Unwrap() error { return e.Kind }

func invalid(table, detail string) error {
	return &FontError{Kind: ErrInvalidFont, Table: table, Detail: detail}
}

func unsupported(table, detail string) error {
	return &FontError{Kind: ErrUnsupportedFormat, Table: table, Detail: detail}
}
