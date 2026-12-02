package onefont

import (
	"reflect"
	"testing"

	"recursiveai.org/go/onefont/internal/fonttest"
)

// TestCharstringTransientArrayDoesNotLeak: "put" stores into the transient
// array, which belongs to one charstring. The charstring below reads slot 0,
// uses it as the index of a put and then draws; if a value from the previous
// glyph survived, the second outline would differ from the first.
func TestCharstringTransientArrayDoesNotLeak(t *testing.T) {
	// -91 0 get(12 21) put(12 20): slot 0 is 0 at the start, so this stores
	// -91 in slot 0; the next run then reads -91 and puts at a bad index.
	main := []byte("0\x8b\f\x15\f\x14")
	face, err := Parse(fonttest.CustomCFF([][]byte{nil, main}, [][]byte{nil}, [][]byte{nil}))
	if err != nil {
		t.Fatal(err)
	}
	var p1, p2 Path
	e1 := face.Outline(1, &p1)
	e2 := face.Outline(1, &p2)
	if (e1 == nil) != (e2 == nil) || !reflect.DeepEqual(p1.Segments, p2.Segments) {
		t.Fatalf("outline changed between calls: %v %v / %v %v", e1, p1.Segments, e2, p2.Segments)
	}
}
