package shaping

import (
	"slices"
	"testing"
)

func TestOrderHebrewMarks(t *testing.T) {
	// Sheva (class 10), dagesh (21), shin dot (24), meteg (22), and an
	// above-mark cantillation (230) after one base, in a scrambled order.
	in := []rune{0x05D1, 0x05BD, 0x05B0, 0x05BC, 0x05C1, 0x0593}
	tx := &Text{Runes: slices.Clone(in), Src: []int32{0, 1, 2, 3, 4, 5}}
	orderHebrewMarks(tx)
	want := []rune{0x05D1, 0x05C1, 0x05BC, 0x05B0, 0x05BD, 0x0593}
	if !slices.Equal(tx.Runes, want) {
		t.Errorf("order %U, want %U", tx.Runes, want)
	}
	// Source indices travel with their characters.
	if want := []int32{0, 4, 3, 2, 1, 5}; !slices.Equal(tx.Src, want) {
		t.Errorf("src %v, want %v", tx.Src, want)
	}
	// Marks that are not Hebrew points keep their order.
	lat := &Text{Runes: []rune{'a', 0x0323, 0x0301}, Src: []int32{0, 1, 2}}
	orderHebrewMarks(lat)
	if !slices.Equal(lat.Runes, []rune{'a', 0x0323, 0x0301}) {
		t.Errorf("Latin marks moved: %U", lat.Runes)
	}
}

func TestIsDefaultIgnorable(t *testing.T) {
	for _, r := range []rune{0xAD, 0x34F, 0x200B, 0x200C, 0x200D, 0x2060, 0xFE0F, 0xFEFF, 0xE0001, 0xE0100, 0xE0FFF} {
		if !IsDefaultIgnorable(r) {
			t.Errorf("%U should be default ignorable", r)
		}
	}
	for _, r := range []rune{'a', 0xAC, 0xAE, 0x200A, 0x2010, 0x206F + 1, 0xFE10, 0x1F600, 0xE1000} {
		if IsDefaultIgnorable(r) {
			t.Errorf("%U should not be default ignorable", r)
		}
	}
}
