#!/bin/sh
# Runs the benchmark rows against the competitors and writes benchstat-ready
# files, one per group, to $OUT (default ./out). Run it from this directory on
# a quiet machine with Go 1.26 or newer; it needs the network once, to fetch
# the competitor modules.
#
#   ./run.sh              all groups
#   ./run.sh shape        one group: shape, parse, text
#   COUNT=3 PROCS=8 ./run.sh   fewer repetitions, other GOMAXPROCS
#
# Each group takes under 20 minutes at the defaults (COUNT=10, 300 ms per
# benchmark). Compare the libraries of one row with benchstat, for example
#   benchstat -col /impl out/shape.txt
# after the sub-benchmark name has been split, or read the files directly.
set -eu
cd "$(dirname "$0")"
OUT=${OUT:-out}
COUNT=${COUNT:-10}
PROCS=${PROCS:-1}
BENCHTIME=${BENCHTIME:-300ms}
GROUPS_TO_RUN=${*:-"parse shape text"}
mkdir -p "$OUT"

# The correctness checks come first: a row is only timed if the libraries agree.
go test -count=1 -run 'Agrees' .

{
	echo "# go: $(go version)"
	echo "# cpu: $(grep -m1 'model name' /proc/cpuinfo 2>/dev/null | cut -d: -f2 | sed 's/^ //')"
	echo "# cores: $(nproc 2>/dev/null || echo ?)  GOMAXPROCS: $PROCS"
	echo "# load before: $(cat /proc/loadavg 2>/dev/null || echo ?)"
} > "$OUT/env.txt"

for g in $GROUPS_TO_RUN; do
	case $g in
	parse) pat='^Benchmark(Parse|Cmap|Advance|Outline)$' ;;
	shape) pat='^BenchmarkShape$' ;;
	text) pat='^Benchmark(Bidi|Segment)$' ;;
	*) echo "unknown group $g" >&2; exit 2 ;;
	esac
	echo "== $g (load $(cut -d' ' -f1 /proc/loadavg 2>/dev/null))"
	GOMAXPROCS=$PROCS go test -run '^$' -bench "$pat" -benchmem -benchtime "$BENCHTIME" -count "$COUNT" -cpu "$PROCS" . | tee "$OUT/$g.txt"
done
echo "# load after: $(cat /proc/loadavg 2>/dev/null || echo ?)" >> "$OUT/env.txt"
