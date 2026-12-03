"""Makes the Brotli test vectors of internal/brotli/testdata.

    python make_vectors.py OUTDIR

Needs the `brotli` Python package (the reference encoder, used as a black box
to produce streams; nothing of it is in onefont). Each vector is NAME.br, the
compressed stream; vectors.txt lists, for every one, the length and SHA-256 of
the data it must decompress to. The inputs are generated from a fixed seed, so
a rerun gives the same data; the streams depend on the encoder's version.
"""
import hashlib, os, random, sys
import brotli

out = sys.argv[1]
os.makedirs(out, exist_ok=True)
rnd = random.Random(7)

words = ("the quick brown fox jumps over the lazy dog and then time people because "
         "information together government international development between important "
         "children different business community university national following without "
         "Привет мир компьютер программа система информация "
         "नमस्ते दुनिया भारत सरकार जानकारी "
         "<html><head><title>Example</title></head><body><div class=\"a\">text</div></body></html> "
         "function return var window document http://www.example.com/index.html").split(" ")
text = " ".join(rnd.choice(words) for _ in range(9000)).encode()
rand = bytes(rnd.randrange(256) for _ in range(20000))
signed = b"".join(int(1000 * (i % 50) - 20000).to_bytes(2, "big", signed=True) for i in range(4000))
rep = b"abcabcabd" * 8000

cases = [
    ("empty", b"", dict(quality=11)),
    ("tiny", b"hello world", dict(quality=11)),
    ("text-q11", text, dict(quality=11, lgwin=22)),
    ("text-q9-w16", text, dict(quality=9, lgwin=16)),
    ("text-q5-w10", text, dict(quality=5, lgwin=10)),
    ("text-q1", text, dict(quality=1, lgwin=18)),
    ("text-q0", text, dict(quality=0, lgwin=24)),
    ("text-font-mode", text, dict(quality=6, mode=brotli.MODE_FONT)),
    ("text-utf8-mode", text, dict(quality=8, mode=brotli.MODE_TEXT)),
    ("random", rand, dict(quality=11)),
    ("signed", signed, dict(quality=10, mode=brotli.MODE_GENERIC)),
    ("repeat", rep, dict(quality=11, lgwin=14)),
    ("repeat-q3", rep, dict(quality=3)),
    ("mixed", text[:20000] + rand[:5000] + text[:20000] + rep[:10000], dict(quality=11, lgwin=20)),
]
manifest = []
for name, data, kw in cases:
    open(os.path.join(out, name + ".br"), "wb").write(brotli.compress(data, **kw))
    manifest.append("%s %d %s\n" % (name, len(data), hashlib.sha256(data).hexdigest()))
open(os.path.join(out, "vectors.txt"), "w").write("".join(manifest))
