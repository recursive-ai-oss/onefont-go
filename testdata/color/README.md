# Colour font test files

`NotoColorEmoji-COLRv1-subset.ttf` and `NotoColorEmoji-CBDT-subset.ttf` are
subsets of Noto Color Emoji 2.057 (noto-emoji commit `fc4ca365e7c2`,
https://github.com/googlefonts/noto-emoji, Copyright 2022 Google Inc.),
licensed under the SIL Open Font License 1.1 (`OFL.txt`). They are cut from
`2D/fonts/Noto-COLRv1.ttf` (SHA-256
`b8e25ea68db82f9e4d0aee921f4420be2be39887bd5c893a2ad98710531f9d0c`) and
`2D/fonts/NotoColorEmoji.ttf` (SHA-256
`15671215ab769fdc7162a045d56fd7d7e477c51b04e6b3c761d914d8fdd6cc44`) with

    pyftsubset <font> --unicodes=U+0031,U+0041,U+2764,U+FE0F,U+200D,U+20E3,U+1F600,U+1F1FA,U+1F1F8,U+1F468,U+1F469,U+1F467,U+1F44D,U+1F3FD,U+1F3F4,U+E0067,U+E0062,U+E0065,U+E006E,U+E007F --layout-features='*' --glyph-names --no-hinting

The subsets keep the `COLR` and `CPAL` tables (version 1) or the `CBDT` and
`CBLC` tables (the font has no outline table at all), the `GSUB` sequences
for a flag, a keycap, a family, a skin tone, a heart with a variation
selector and the England flag tag sequence, and the `cmap`. SHA-256 of the
subsets:

- `NotoColorEmoji-COLRv1-subset.ttf` `b1793bfe7f41a86850d77719de78ddd7f6b67a8eaae3dba538a233834242d36b`
- `NotoColorEmoji-CBDT-subset.ttf` `19713aff734f0e3628481f192db1bf9d7a0f07148ab547e369d636d1fbd43c54`
