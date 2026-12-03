# Web font test files

`make.py` wraps the plain fonts here as WOFF and WOFF2 files (fontTools and
brotli); the tests unwrap each file and compare the result with its plain
font. The synthetic fonts (`truetype.ttf`, `cff.otf`, `cff2.otf`,
`collection.ttc`) are written by `TestWriteWebFontSources`. `collection.woff2`
and `bomb.woff2` are built by `make.py` itself, since fontTools writes
neither.

`NotoSans-Subset-Regular.ttf` is a subset of Noto Sans
(https://github.com/notofonts/latin-greek-cyrillic, Copyright 2015 Google
LLC), licensed under the SIL Open Font License 1.1 (`OFL.txt`). SHA-256
`718bd9fc0d53f0cce00b9896c3c7058c1f9c32177ed5b09bd32e79290e15b0a9`. The
`NotoSans-Subset-Regular*.woff*` files are that font wrapped.
