# Performance

Measured with `bench/run.sh` (method, inputs and fonts in [bench/README.md](../bench/README.md)) on an AMD Ryzen 9
7950X3D (32 threads), Linux, Go 1.26.8, `GOMAXPROCS=1`, alone on the machine (load average 1.0 to 1.4 for the whole
run), 10 runs per row, medians. Before any row is timed, the libraries' outputs are checked to agree (glyphs,
clusters, advances and offsets; outlines; runs; boundaries). The ratio is the other library's time divided by
onefont's, so above 1 means onefont is faster. onefont allocates nothing per call in every steady-state row.

| Row | onefont | golang.org/x/image/font/sfnt | github.com/go-text/typesetting |
|---|---:|---:|---:|
| Parse a TrueType face | 365 ns | 9.2× | 828× |
| Parse a CFF face | 369 ns | 20× | 211× |
| Parse, then cmap, advance and one outline (TrueType / CFF) | 2.7 / 5.3 µs | 1.5× / 1.8× | 114× / 15× |
| cmap lookups of a text (TrueType / CFF) | 1.2 / 0.8 µs | 3.6× / 2.6× | 1.1× / 1.3× |
| Advances (TrueType / CFF) | 1.4 / 0.9 µs | 2.5× / 2.5× | 1.9× / 1.9× |
| Glyph outlines (TrueType / CFF) | 128 / 147 µs | 2.0× / 1.8× | 2.1× / 4.5× |

| Shaping a paragraph | onefont | github.com/go-text/typesetting/shaping |
|---|---:|---:|
| Latin | 109 µs | 1.12× |
| Arabic | 111 µs | 1.23× |
| Devanagari | 456 µs | 1.02× |
| Thai | 90 µs | 1.48× |
| CJK | 32 µs | 1.88× |
| Mixed scripts | 87 µs | 1.44× |

| Text | onefont | golang.org/x/text/unicode/bidi | github.com/rivo/uniseg |
|---|---:|---:|---:|
| Bidi (English / mixed / CJK) | 22 / 12 / 19 µs | 1.6× / 1.9× / 1.6× | |
| Graphemes (4 texts) | 4.3–8.3 µs | | 1.1×–3.1× |
| Line breaks (4 texts) | 8.3–18.5 µs | | 1.3×–2.5× |
| Words (4 texts) | 5.3–10.3 µs | | 1.5×–1.7× |
| Sentences (4 texts) | 3.1–6.0 µs | | 2.8×–3.0× |

Versions compared: golang.org/x/image v0.48.0, golang.org/x/text v0.44.0, github.com/go-text/typesetting v0.3.5,
github.com/rivo/uniseg v0.4.7.
