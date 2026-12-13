#!/usr/bin/env bash
# E3: run one coordinator sweep and keep its results (CP24, ADR 0030).
# Usage, from the repo root:  experiments/e3-scaling-out/coordinator.sh <label> <range-size> [seeds]
#   label       names the setup, such as 1m-4w (one machine, 4 workers) or 2m-8w
#   range-size  seeds per lease: 1, 10, or 100
# Then start "diaspore worker" on each machine (see README.md). Results go to results/<label>-r<range>/.
set -euo pipefail
label=${1:?label, such as 2m-8w}
size=${2:?range size, such as 10}
seeds=${3:-1-5000}
out="experiments/e3-scaling-out/results/${label}-r${size}"
rm -rf "$out"
exec diaspore coordinator -seeds "$seeds" -config examples/kv/diaspore.yaml -range "$size" -lease 10s -out "$out"
