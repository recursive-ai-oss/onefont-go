# Conformance

onefont is tested against the Unicode conformance files and against the
onefont conformance suite, a language-neutral set of cases whose expectations
come from the specifications and from HarfBuzz's output, shared by the
onefont libraries for other languages.

| Suite | Cases | Pass | Not matched |
|---|---:|---:|---|
| Bidi (UAX #9: BidiTest, BidiCharacterTest) | 582,553 | 582,553 | 0 |
| Segmentation (UAX #14, #29 conformance files and suite cases) | 25,063 | 25,052 | 11: dictionary line-breaking cases whose word lists differ from the reference's |
| Unicode properties | 4,837 | 4,837 | 0 |
| Parse | 922 | 922 | 0 |
| Fallback | 86 | 86 | 0 |
| Shape | 3,037 | 3,034 | 3: Tai Tham, which differ from the reference shaper |

The Unicode conformance files are not stored here. To run them, set
`ONEFONT_CONFORMANCE_DIR` to a directory holding `BidiTest.txt`,
`BidiCharacterTest.txt`, `GraphemeBreakTest.txt`, `WordBreakTest.txt`,
`SentenceBreakTest.txt` and `LineBreakTest.txt` from
<https://www.unicode.org/Public/17.0.0/ucd/>; without it those tests are
skipped. Fuzz targets cover the parsers, the shaper and the bidi, segmentation
and fallback code (`go test -fuzz`).
