// Package webfont unwraps WOFF 1.0 and WOFF 2.0 files (W3C Recommendations)
// to the sfnt font they hold.
//
// Input is untrusted: every offset and length is checked against the file,
// the output never exceeds the limit the caller gives, and a damaged file
// gives an error, never a panic.
package webfont

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"sort"
)

// Errors a file can cause.
var (
	// ErrNotWebFont reports data that does not start with the WOFF or WOFF2
	// signature.
	ErrNotWebFont = errors.New("webfont: not a WOFF or WOFF2 file")
	// ErrInvalid reports a file the format does not allow.
	ErrInvalid = errors.New("webfont: invalid file")
	// ErrTooLarge reports a font that would unpack to more than the limit.
	ErrTooLarge = errors.New("webfont: font larger than the limit")
)

func invalid(detail string) error { return errors.Join(ErrInvalid, errors.New(detail)) }

// Format is the kind of a web font file.
type Format uint8

// Web font formats.
const (
	None Format = iota
	WOFF
	WOFF2
)

const (
	sigWOFF  = 0x774F4646 // 'wOFF'
	sigWOFF2 = 0x774F4632 // 'wOF2'
	tagTTCF  = 0x74746366 // 'ttcf'
)

// Detect reports which web font signature data starts with.
func Detect(data []byte) Format {
	if len(data) < 4 {
		return None
	}
	switch binary.BigEndian.Uint32(data) {
	case sigWOFF:
		return WOFF
	case sigWOFF2:
		return WOFF2
	}
	return None
}

// Unwrap returns the sfnt font (or TrueType collection) a WOFF or WOFF2 file
// holds. A font that would be larger than maxOut bytes gives ErrTooLarge.
func Unwrap(data []byte, maxOut int) ([]byte, error) {
	switch Detect(data) {
	case WOFF:
		return unwrapWOFF(data, maxOut)
	case WOFF2:
		return unwrapWOFF2(data, maxOut)
	}
	return nil, ErrNotWebFont
}

// table is one font table on its way to the output sfnt.
type table struct {
	tag      uint32
	data     []byte
	checksum uint32
}

func be32(b []byte, off int) uint32 { return binary.BigEndian.Uint32(b[off:]) }
func be16(b []byte, off int) int    { return int(binary.BigEndian.Uint16(b[off:])) }

// checksum sums the table as big-endian 32-bit words, with the last word
// padded with zeros (OpenType "Table checksums").
func checksum(b []byte) uint32 {
	var sum uint32
	for len(b) >= 4 {
		sum += binary.BigEndian.Uint32(b)
		b = b[4:]
	}
	if len(b) > 0 {
		var w [4]byte
		copy(w[:], b)
		sum += binary.BigEndian.Uint32(w[:])
	}
	return sum
}

// ---- WOFF 1.0 ----

func unwrapWOFF(data []byte, maxOut int) ([]byte, error) {
	if len(data) < 44 {
		return nil, invalid("WOFF header outside the file")
	}
	flavor := be32(data, 4)
	if int(be32(data, 8)) > len(data) || int(be32(data, 8)) < 44 {
		return nil, invalid("WOFF length does not fit the file")
	}
	n := be16(data, 12)
	if n == 0 || flavor == tagTTCF {
		return nil, invalid("WOFF has no tables or a collection flavor")
	}
	if 44+20*n > len(data) {
		return nil, invalid("WOFF table directory outside the file")
	}
	tables := make([]table, 0, n)
	total := 12 + 16*n
	prev := uint32(0)
	type span struct{ lo, hi int }
	var spans []span
	var zr io.ReadCloser
	for i := 0; i < n; i++ {
		e := 44 + 20*i
		tag, off, comp, orig, sum := be32(data, e), int(be32(data, e+4)), int(be32(data, e+8)), int(be32(data, e+12)), be32(data, e+16)
		if i > 0 && tag <= prev {
			return nil, invalid("WOFF table directory is not in ascending tag order")
		}
		prev = tag
		if off < 0 || comp < 0 || orig < 0 || off > len(data) || comp > len(data)-off || comp > orig {
			return nil, invalid("WOFF table outside the file")
		}
		spans = append(spans, span{off, off + comp})
		total += (orig + 3) &^ 3
		if total > maxOut || total < 0 {
			return nil, ErrTooLarge
		}
		raw := data[off : off+comp]
		var tab []byte
		if comp == orig {
			tab = raw
		} else {
			// One reader serves every table: a small file can list tens of
			// thousands.
			var err error
			if zr == nil {
				zr, err = zlib.NewReader(bytes.NewReader(raw))
			} else {
				err = zr.(zlib.Resetter).Reset(bytes.NewReader(raw), nil)
			}
			if err != nil {
				return nil, invalid("WOFF table is not zlib data")
			}
			tab, err = io.ReadAll(io.LimitReader(zr, int64(orig)+1))
			if err != nil || len(tab) != orig {
				return nil, invalid("WOFF table does not inflate to its original length")
			}
		}
		tables = append(tables, table{tag: tag, data: tab, checksum: sum})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].lo < spans[j].lo })
	for i := 1; i < len(spans); i++ {
		if spans[i].lo < spans[i-1].hi {
			return nil, invalid("WOFF tables overlap")
		}
	}
	return buildSfnt(flavor, tables), nil
}

// buildSfnt writes an sfnt file: the offset table, the table records in tag
// order, then the tables, each padded to four bytes. tables must be sorted by
// tag.
func buildSfnt(flavor uint32, tables []table) []byte {
	n := len(tables)
	size := 12 + 16*n
	for _, t := range tables {
		size += (len(t.data) + 3) &^ 3
	}
	out := make([]byte, 12+16*n, size)
	binary.BigEndian.PutUint32(out, flavor)
	binary.BigEndian.PutUint16(out[4:], uint16(n))
	pow, log := 1, 0
	for pow*2 <= n {
		pow, log = pow*2, log+1
	}
	binary.BigEndian.PutUint16(out[6:], uint16(pow*16))
	binary.BigEndian.PutUint16(out[8:], uint16(log))
	binary.BigEndian.PutUint16(out[10:], uint16(n*16-pow*16))
	for i, t := range tables {
		r := out[12+16*i:]
		binary.BigEndian.PutUint32(r, t.tag)
		binary.BigEndian.PutUint32(r[4:], t.checksum)
		binary.BigEndian.PutUint32(r[8:], uint32(len(out)))
		binary.BigEndian.PutUint32(r[12:], uint32(len(t.data)))
		out = append(out, t.data...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	return out
}
