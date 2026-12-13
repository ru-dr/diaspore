#!/usr/bin/env bash
# Replays every .pappus the E1 sweep wrote with the real `diaspore replay`, and writes replays.csv:
# cell, seed, exit code (0 = same trace hash, 1 = different, 2 = could not replay).
# Run from the repo root, after main.go: experiments/e1-find-and-replay/replay.sh <work folder> [parallel]
set -euo pipefail
work=${1:?usage: replay.sh <work folder> [parallel]}
par=${2:-16}
out=experiments/e1-find-and-replay/results
bin=$work/diaspore
go build -o "$bin" ./cmd/diaspore

one() {
  f=$1
  cell=$(basename "$(dirname "$(dirname "$f")")")
  seed=$(basename "$f" .pappus); seed=${seed#seed-}
  tmp=$(mktemp -d)
  set +e
  "$BIN" replay -out "$tmp" "$f" >/dev/null 2>&1
  code=$?
  set -e
  rm -rf "$tmp"
  echo "$cell,$seed,$code"
}
export -f one
export BIN=$bin

{
  echo "cell,seed,exit"
  find "$work" -name '*.pappus' | sort | xargs -P "$par" -I{} bash -c 'one "$@"' _ {} | sort -t, -k1,1 -k2,2n
} > "$out/replays.csv"

awk -F, 'NR>1 { n[$1]++; if ($3==0) ok[$1]++; t++; if ($3==0) tok++ }
  END { for (c in n) printf "%-26s %4d/%-4d same hash\n", c, ok[c], n[c]; printf "total %d/%d same hash\n", tok, t }' \
  "$out/replays.csv" | sort
