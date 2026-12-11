# Guide

More examples than the README shows.

Fonts come in as byte slices; the library opens no files and finds no system
fonts. Errors are values you match with `errors.Is`.

**Load a font and shape a string**

```go
data, _ := os.ReadFile("NotoSans-Regular.ttf")
face, err := onefont.Parse(data)
if err != nil {
	log.Fatal(err)
}
run, err := onefont.Shape("Hello", face)
if err != nil {
	log.Fatal(err)
}
for i, g := range run.All() {
	fmt.Println(i, g.Glyph, g.Cluster, g.AdvanceX)
}
```

Glyph IDs, clusters (byte offsets into the text), advances and offsets come
back in font units, in the visual order `hb-shape` prints them. Script and
direction are taken from the text; options (`WithDirection`, `WithScript`,
`WithLanguage`, `WithFeatures`) override them.

**Mixed-direction text with font fallback**

```go
chain := onefont.NewFallbackChain(latin, hebrew, emoji) // *Face or *Instance values
for sr, err := range onefont.ShapeText("abc אבג 123", chain) {
	if err != nil {
		log.Fatal(err)
	}
	// sr.Start and sr.End are byte offsets in the text, sr.Font indexes the
	// chain, sr.Level is the bidi level, sr.Run holds the glyphs.
	// Runs arrive in visual order, left to right.
	draw(sr)
}
```

`ShapeText` resolves bidi (UAX #9), picks a font per grapheme cluster, shapes
every piece with its own font in its own direction and yields the pieces as
they are displayed. See `ExampleShaper_ShapeText`.

**Break lines**

```go
for b := range onefont.LineBreaks(text) {
	fmt.Println(b.Pos, b.Mandatory) // a line may end before byte b.Pos
}
for line, forced := range onefont.Lines(text) {
	fmt.Printf("%q %v\n", line, forced)
}
```

See `ExampleLineBreaks` and `ExampleLines`. Graphemes, words and sentences
work the same way (`Graphemes`, `Words`, `Sentences` and the `…Breaks` forms).

**Glyph outlines**

```go
path, err := face.GlyphPath(face.GlyphIndex('A'))
if err != nil {
	log.Fatal(err)
}
// Outlines are y up. Scale to 16 px per em and flip for a y-down canvas:
path.Transform(onefont.Scale(16/float32(face.UnitsPerEm()), -16/float32(face.UnitsPerEm())))
for seg := range path.All() {
	fmt.Println(seg.Kind, seg.Pts) // PathMove, PathLine, PathQuad, PathCubic, PathClose
}
```

See `ExampleFace_GlyphPath`, `ExampleFace_Outline` and `ExampleScale`.


## Two layers

The happy path is built from the low-level API and uses nothing you cannot
reach yourself. The low layer gives full access: `Parse` a `Face`, read its
tables (`Face.Table`), look up glyphs, draw outlines into your own `PathSink`,
make an `Instance` of a variable font, fill a reusable `Run` with a `Shaper`,
resolve a `Bidi`, cut text with a `Segmenter`, split it over a
`FallbackChain`. Keep a `Shaper` and a `Run` and shaping allocates nothing
once their buffers have grown. The package documentation (`go doc onefont`)
has the map of the API, the units and offsets rules and the concurrency table.
