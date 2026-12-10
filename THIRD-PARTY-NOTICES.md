# Third-party notices

onefont-go is licensed `MIT OR Apache-2.0` (see `LICENSE-MIT`, `LICENSE-APACHE`). Two kinds of third-party
data are built into it, and test fonts are included.

## Unicode Character Database

The property tables in `internal/ucd` are generated from the Unicode Character Database 17.0.0, which is
© Unicode, Inc. and distributed under the Unicode License v3 (`LICENSE-UNICODE`;
<https://www.unicode.org/license.txt>).

## Word lists for dictionary line breaking

`internal/dict/data/*.bin` are word lists packed into minimal automata by `tools/dictgen`, which fetches each
list from the address below, checks its SHA-256 and writes the table. The lists are the dictionary data files
of the ICU project (<https://github.com/unicode-org/icu>, directory `icu4c/source/data/brkitr/dictionaries/`),
read as data only; no ICU code is part of this module. ICU's data files are distributed under the Unicode
License v3, the text of which is in `LICENSE-UNICODE` and applies to the four lists below as the files' own
headers say ("License & terms of use: http://www.unicode.org/copyright.html"). ICU is
Copyright © 1991-2026 Unicode, Inc. and others.

| Script | File and ICU commit | SHA-256 | Words kept | Table size |
|---|---|---|---:|---:|
| Thai | `thaidict.txt` at `929cf40ecbf464bb133113995185c7353f2e106d` | `3166abde40c0f44ab91c28f5ce96d7d1472cb7882e1c0bda0a72f8f69dba4274` | 26,383 | 151 KiB |
| Lao | `laodict.txt` at `571d12abfbe73a974fbe9d260b85975cbfd5f43c` | `3c876934a3fa81031d2333525eafaca6a7c9f842e3b98f18c38880420afb5d36` | 30,550 | 194 KiB |
| Khmer | `khmerdict.txt` at `61607c27732906d36c5bd4d23ecc092f89f53a2b` | `87bee2d17cd5148aa36957eb05409eefc124de8ad519b81b789298ef3e60b5d9` | 80,999 | 518 KiB |
| Burmese | `burmesedict.txt` at `61607c27732906d36c5bd4d23ecc092f89f53a2b` | `61d8abc3d9102b2f9bf0c9f44db0d7ab89b18172d8cd26832e4c83174bd8673b` | 41,062 | 298 KiB |

Each file is fetched from `https://raw.githubusercontent.com/unicode-org/icu/<commit>/icu4c/source/data/brkitr/dictionaries/<file>`.
Words with a character outside the script's letters and marks (punctuation, Latin text) are dropped.

### Thai

Copyright (c) 2006-2015 International Business Machines Corporation, Apple Inc., and others. All Rights Reserved.
License & terms of use: <http://www.unicode.org/copyright.html> (the Unicode License v3 in `LICENSE-UNICODE`).

### Khmer

Copyright (c) 2011-2015 International Business Machines Corporation and others. All Rights Reserved.
License & terms of use: <http://www.unicode.org/copyright.html> (the Unicode License v3 in `LICENSE-UNICODE`).

### Lao

The Lao list is the Lao word list of Brian Eugene Wilson and Robert Martin Campbell, with special thanks to Erik
Mundall, Arlyta Keosamone and Bualong Nyoukmai (<https://github.com/rober42539/lao-dictionary>, version of
Nov 22, 2020, commit `4aa4567ebc3f86a09fbc5a6948ea05ea411707e1`), as redistributed in ICU, which carries the
notice below with the list. Copyright (c) 2015 International Business Machines Corporation and others.

    Copyright (C) 2013 Brian Eugene Wilson, Robert Martin Campbell.
    All rights reserved.

    Redistribution and use in source and binary forms, with or without modification,
    are permitted provided that the following conditions are met:

    Redistributions of source code must retain the above copyright notice, this
    list of conditions and the following disclaimer. Redistributions in binary
    form must reproduce the above copyright notice, this list of conditions and
    the following disclaimer in the documentation and/or other materials
    provided with the distribution.

    THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
    ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
    WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
    DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR
    ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
    (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
    LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
    ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
    (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
    SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

### Burmese

The Burmese list is `burmese-word-list.txt` of LeRoy Benjamin Sharon, with special thanks to Robert Martin
Campbell, from the Myanmar Karen Word Lists project (<https://github.com/kanyawtech/myanmar-karen-word-lists>),
as redistributed in ICU, which carries the notice below with the list. Copyright (c) 2015 International
Business Machines Corporation and others.

    Copyright (c) 2013, LeRoy Benjamin Sharon
    All rights reserved.

    Redistribution and use in source and binary forms, with or without modification,
    are permitted provided that the following conditions are met:

      Redistributions of source code must retain the above copyright notice, this
      list of conditions and the following disclaimer.

      Redistributions in binary form must reproduce the above copyright notice, this
      list of conditions and the following disclaimer in the documentation and/or
      other materials provided with the distribution.

      Neither the name Myanmar Karen Word Lists, nor the names of its
      contributors may be used to endorse or promote products derived from
      this software without specific prior written permission.

    THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
    ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
    WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
    DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR
    ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
    (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
    LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
    ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
    (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
    SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

## Test fonts

`testdata/color/` holds two subsets of Noto Color Emoji 2.057 (Copyright 2022 Google Inc., licensed under the
SIL Open Font License 1.1, `testdata/color/OFL.txt`), used by the colour glyph tests; `testdata/color/README.md`
lists the source files, their SHA-256 and the subsetting command. `testdata/fonts` and `testdata/webfont` hold
other OFL-licensed test fonts with their own notices. None of them is part of the library.
