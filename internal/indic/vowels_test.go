package indic

import (
	"bufio"
	"fmt"
	"os"
	"testing"

	"recursiveai.org/go/onefont/internal/ucd"
)

// TestDottedCirclePairs checks badPair over every vowel, avagraha and
// placeholder base and every sign of the ten Indic blocks against the pairs
// that testdata/dotted_circle_pairs.py read from HarfBuzz over a font with a
// glyph for every character of the blocks. The pairs hold for every vowel
// sign, not just those a subset font happens to contain.
func TestDottedCirclePairs(t *testing.T) {
	f, err := os.Open("testdata/dotted_circle_pairs.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want := map[[2]rune]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var a, b rune
		if _, err := fmt.Sscanf(sc.Text(), "%X %X", &a, &b); err != nil {
			t.Fatal(err)
		}
		want[[2]rune{a, b}] = true
	}
	extra := map[rune]bool{0x950: true, 0xa74: true, 0xad0: true, 0xbd0: true, 0xb83: true, 0xcf1: true, 0xcf2: true, 0xd4e: true}
	bad, checked := 0, 0
	for block := rune(0x900); block < 0xE00; block += 0x80 {
		for base := block; base < block+0x80; base++ {
			switch ucd.IndicSyllabicCategoryOf(base) {
			case ucd.InSC_Vowel_Independent, ucd.InSC_Avagraha, ucd.InSC_Consonant_Placeholder:
			default:
				if !extra[base] {
					continue
				}
			}
			for sign := block; sign < block+0x80; sign++ {
				switch ucd.IndicSyllabicCategoryOf(sign) {
				case ucd.InSC_Vowel_Dependent, ucd.InSC_Nukta, ucd.InSC_Bindu, ucd.InSC_Visarga,
					ucd.InSC_Virama, ucd.InSC_Cantillation_Mark, ucd.InSC_Tone_Mark:
				default:
					continue
				}
				checked++
				if got := badPair(base, sign); got != want[[2]rune{base, sign}] {
					bad++
					if bad <= 20 {
						t.Errorf("badPair(%04X, %04X) = %v, want %v", base, sign, got, !got)
					}
				}
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d pairs differ", bad, checked)
	}
}
