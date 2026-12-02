"""Generates dotted_circle_pairs.txt: the (base, sign) pairs of the Indic
blocks U+0900..U+0DFF that a shaping engine gives a dotted circle, read from
hb-shape output over a generated font that has a glyph for every character of
the blocks (so no pair is missed for lack of a glyph).

Usage: python dotted_circle_pairs.py IndicSyllabicCategory.txt > dotted_circle_pairs.txt
Needs fontTools and uharfbuzz. HarfBuzz 15.0.0 produced the checked-in file.
"""
import io, sys
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
import uharfbuzz as hb

isc = {}
for l in open(sys.argv[1]):
    l = l.split('#')[0].strip()
    if not l:
        continue
    r, c = [x.strip() for x in l.split(';')]
    a, _, b = r.partition('..')
    for cp in range(int(a, 16), int(b or a, 16) + 1):
        isc[cp] = c
blocks = {'Deva': (0x900, 0x97f), 'Beng': (0x980, 0x9ff), 'Guru': (0xa00, 0xa7f),
          'Gujr': (0xa80, 0xaff), 'Orya': (0xb00, 0xb7f), 'Taml': (0xb80, 0xbff),
          'Telu': (0xc00, 0xc7f), 'Knda': (0xc80, 0xcff), 'Mlym': (0xd00, 0xd7f),
          'Sinh': (0xd80, 0xdff)}
cps = sorted(set([cp for cp in range(0x900, 0xe00)] + [0x25cc, 0x200c, 0x200d, 0x20]))
names = ['.notdef'] + ['g%X' % c for c in cps]
fb = FontBuilder(1000, isTTF=True)
fb.setupGlyphOrder(names)
fb.setupCharacterMap({c: 'g%X' % c for c in cps})
pen = TTGlyphPen(None)
pen.moveTo((0, 0)); pen.lineTo((0, 100)); pen.lineTo((100, 0)); pen.closePath()
fb.setupGlyf({n: pen.glyph() for n in names})
fb.setupHorizontalMetrics({n: (500, 0) for n in names})
fb.setupHorizontalHeader(ascent=800, descent=-200)
fb.setupNameTable({'familyName': 'P', 'styleName': 'R'})
fb.setupOS2(); fb.setupPost()
buf = io.BytesIO(); fb.save(buf)
font = hb.Font(hb.Face(buf.getvalue()))
dc = names.index('g25CC')

signs = ('Vowel_Dependent', 'Nukta', 'Bindu', 'Visarga', 'Virama', 'Cantillation_Mark', 'Tone_Mark')
extra_bases = (0x950, 0xa74, 0xad0, 0xbd0, 0xb83, 0xcf1, 0xcf2, 0xd4e)
for sc, (a, b) in blocks.items():
    bases = [c for c in range(a, b + 1) if isc.get(c) in ('Vowel_Independent', 'Avagraha', 'Consonant_Placeholder') or c in extra_bases]
    marks = [c for c in range(a, b + 1) if isc.get(c) in signs]
    for v in bases:
        for m in marks:
            hbuf = hb.Buffer(); hbuf.add_str(chr(v) + chr(m)); hbuf.guess_segment_properties()
            hb.shape(font, hbuf, {})
            if dc in [i.codepoint for i in hbuf.glyph_infos]:
                print('%04X %04X' % (v, m))
