#!/usr/bin/env python3
"""Compares the output of run.sh as a Markdown table.

usage: analyze.py <out dir> <percentile> [title]

Benchmarks which only differ by their /pad=N suffix are averaged into one row.
Intervals are 95% bootstrap intervals, resampling runs.
"""

import math
import random
import re
import sys
from collections import defaultdict
from pathlib import Path

RESAMPLES = 1000
CONFIDENCE = 0.95
SEED = 1  # Makes the report reproducible.

BASE, PR, NOISE = "main", "pr", "main2"
GEOMEAN = "**geomean**"
MIN_SAMPLES_FOR_CI = 5

PROCS_SUFFIX = re.compile(r"-\d+$")
PAD_SUFFIX = re.compile(r"/pad=\d+$")


def parse(path):
    """Returns {unit: {row: {benchmark: [value per run]}}}."""
    units = defaultdict(lambda: defaultdict(lambda: defaultdict(list)))
    for line in path.read_text().splitlines():
        fields = line.split()
        # e.g. BenchmarkLoop/call/pad=0-4  1000  1.29 ns/op  0 B/op
        if len(fields) < 4 or not fields[0].startswith("Benchmark"):
            continue

        name = PROCS_SUFFIX.sub("", fields[0]).removeprefix("Benchmark")
        for value, unit in zip(fields[2::2], fields[3::2]):
            units[unit][PAD_SUFFIX.sub("", name)][name].append(float(value))
    return units


def percentile(values, p):
    values = sorted(values)
    pos = (len(values) - 1) * p / 100
    low, high = math.floor(pos), math.ceil(pos)
    return values[low] + (values[high] - values[low]) * (pos - low)


def estimate(benches, p, rng=None):
    """Averages the percentile of each benchmark, resampled if rng is given."""
    total = 0
    for values in benches.values():
        if rng:
            values = rng.choices(values, k=len(values))
        total += percentile(values, p)
    return total / len(benches)


def ratios(base, other, rows, p, rng=None):
    """Returns {row: other/base}, including their geomean."""
    result = {}
    for row in rows:
        b, o = estimate(base[row], p, rng), estimate(other[row], p, rng)
        if b > 0 and o > 0:
            result[row] = o / b
    if len(result) > 1:
        result[GEOMEAN] = math.exp(sum(map(math.log, result.values())) / len(result))
    return result


def compare(base, other, rows, p):
    """Returns {row: "delta% (low% to high%)"}."""
    rng = random.Random(SEED)
    point = ratios(base, other, rows, p)
    samples = defaultdict(list)
    if all(len(v) >= MIN_SAMPLES_FOR_CI for r in rows for v in base[r].values()):
        for _ in range(RESAMPLES):
            for row, ratio in ratios(base, other, rows, p, rng).items():
                samples[row].append(ratio)

    tail = (1 - CONFIDENCE) / 2 * 100
    cells = {}
    for row, ratio in point.items():
        cells[row] = f"{ratio - 1:+.2%}"
        if samples[row]:
            low, high = (percentile(samples[row], q) for q in (tail, 100 - tail))
            cells[row] += f" ({low - 1:+.2%} to {high - 1:+.2%})"
    return cells


def main():
    out, p = Path(sys.argv[1]), float(sys.argv[2])
    title = sys.argv[3] if len(sys.argv) > 3 else out.name
    runs = {v: parse(out / f"{v}.txt") for v in (BASE, PR, NOISE)}
    if not runs[BASE]:
        sys.exit(f"no benchmarks in {out}")

    print(f"### {title}\n")
    for unit, base in runs[BASE].items():
        rows = [r for r in base if all(r in runs[v][unit] for v in runs)]
        pr = compare(base, runs[PR][unit], rows, p)
        noise = compare(base, runs[NOISE][unit], rows, p)

        count = len(next(iter(base[rows[0]].values())))
        print(f"`{unit}`, P{p:g} of {count} runs\n")
        print("| benchmark | main | pr | pr vs main | main vs itself |")
        print("|---|--:|--:|--:|--:|")
        for row in rows + [GEOMEAN] * (GEOMEAN in pr):
            values = ["", ""]
            if row != GEOMEAN:
                values = [f"{estimate(u[row], p):.4g}" for u in (base, runs[PR][unit])]
            print(f"| {row} | {' | '.join(values)} | {pr.get(row, 'n/a')} | {noise.get(row, 'n/a')} |")
        print()


if __name__ == "__main__":
    main()
