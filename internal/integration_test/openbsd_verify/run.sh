#!/usr/bin/env bash
# Interleaves short benchmark runs of two source trees, so that machine noise
# hits both alike. main2 is a second copy of main: its delta is the noise floor.
#
# usage: run.sh <main tree> <pr tree> <out dir> <rounds> <package dir> <bench regex> <benchtime>
# e.g.   run.sh ../main . out 40 internal/integration_test/bench Invocation 50ms
set -euo pipefail

main=$(cd "$1" && pwd)
pr=$(cd "$2" && pwd)
mkdir -p "$3"
out=$(cd "$3" && pwd)
rounds=$4 pkg=$5 bench=$6 benchtime=$7

bins=$(mktemp -d)
trap 'rm -rf "$bins"' EXIT

(cd "$main" && go test -trimpath -tags openbsd_verify -c -o "$bins/main" "./$pkg")
(cd "$pr" && go test -trimpath -tags openbsd_verify -c -o "$bins/pr" "./$pkg")
cp "$bins/main" "$bins/main2"

# Both trees have the same inputs, so all variants run from the same directory.
cd "$pr/$pkg"

variants=(main pr main2)
for ((round = 0; round < rounds; round++)); do
  for ((i = 0; i < ${#variants[@]}; i++)); do
    # Rotate the order, so that no variant always runs first.
    v=${variants[(round + i) % ${#variants[@]}]}
    "$bins/$v" -test.run '^$' -test.bench "$bench" -test.benchtime "$benchtime" -test.timeout 30m >>"$out/$v.txt"
  done
done
