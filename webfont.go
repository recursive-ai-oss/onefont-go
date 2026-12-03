package onefont

import (
	"errors"
	"fmt"

	"recursiveai.org/go/onefont/internal/webfont"
)

// defaultMaxWebFont is the largest font UnwrapWebFont unpacks unless
// WithMaxFontSize says otherwise.
const defaultMaxWebFont = 64 << 20

// WebFontOption configures [UnwrapWebFont].
type WebFontOption func(*webFontConfig)

type webFontConfig struct{ maxSize int }

// WithMaxFontSize sets the largest font, in bytes, that [UnwrapWebFont]
// unpacks: a file that would unpack to more is refused with an error wrapping
// [ErrLimit]. The default is 64 MiB. A web font is compressed, so this limit,
// not the file's size, is what stops a small file from asking for a very
// large amount of memory. A value below 1 means the default.
func WithMaxFontSize(n int) WebFontOption {
	return func(c *webFontConfig) {
		if n > 0 {
			c.maxSize = n
		}
	}
}

// IsWebFont reports whether data starts with the signature of a WOFF or WOFF2
// file. It looks at four bytes and says nothing about whether the rest is
// valid; [UnwrapWebFont] does that.
func IsWebFont(data []byte) bool { return webfont.Detect(data) != webfont.None }

// UnwrapWebFont unpacks a WOFF 1.0 or WOFF 2.0 file (W3C Recommendations) to
// the sfnt font it holds, ready for [Parse]: a plain font, or a TrueType
// collection for a WOFF2 file of a collection. The result is a new slice; the
// input is not kept. WOFF tables are inflated and checked against their
// stated lengths, and a WOFF2 file's Brotli stream is decoded and its glyf,
// loca and hmtx transforms reversed, so the glyph data of the result can differ in
// encoding (never in meaning) from the font the file was made from; table
// checksums and the head table's checkSumAdjustment are recomputed. The
// metadata and private data blocks are skipped.
//
// Data that is not a web font at all (no signature) gives an error wrapping
// [ErrUnsupportedFormat]; use [IsWebFont] to tell plain fonts from web fonts
// first. A damaged file gives an error wrapping [ErrInvalidFont], and one
// that would unpack past the limit ([WithMaxFontSize]) an error wrapping
// [ErrLimit]. It never panics and never allocates much more than the limit.
func UnwrapWebFont(data []byte, opts ...WebFontOption) ([]byte, error) {
	cfg := webFontConfig{maxSize: defaultMaxWebFont}
	for _, o := range opts {
		o(&cfg)
	}
	out, err := webfont.Unwrap(data, cfg.maxSize)
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, webfont.ErrNotWebFont):
		return nil, &FontError{Err: ErrUnsupportedFormat, Table: "sfnt", Detail: "not a WOFF or WOFF2 file"}
	case errors.Is(err, webfont.ErrTooLarge):
		return nil, fmt.Errorf("%w: the unpacked font is larger than %d bytes", ErrLimit, cfg.maxSize)
	}
	// Keep the detail of the internal error beside the sentinel.
	return nil, &FontError{Err: ErrInvalidFont, Table: "web font", Detail: detailOf(err)}
}

// detailOf returns the human part of an internal error: the text after the
// sentinel it wraps.
func detailOf(err error) string {
	type joined interface{ Unwrap() []error }
	if j, ok := err.(joined); ok {
		if es := j.Unwrap(); len(es) == 2 {
			return es[1].Error()
		}
	}
	return err.Error()
}
