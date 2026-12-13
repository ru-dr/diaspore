# E1: Find and replay

Write-up: [REPORT.md, E1](../REPORT.md#e1-find-and-replay).

- `main.go` sweeps `examples/kv` with each bug (`flush`, `stale-reads`, and `none` as the control) under six fault mixes, seeds 1 to 500 each, with both checkers on. It writes `results/summary.csv` (one row per bug and mix) and `results/seeds.csv` (one row per seed), plus a `.pappus` per failing seed in the work folder. `seeds.csv` (900 KB) is not committed; rerunning `main.go` gives the same file, since every run is deterministic.
- `replay.sh <work folder> [parallel]` replays every `.pappus` with the real `diaspore replay` and writes `results/replays.csv` (exit 0 = same trace hash).
- `plot.py` draws `results/e1-failure-rate.png` and `results/e1-checkers.png` from `results/summary.csv`.
- Results: Intel Core i7-13650HX, 16 GB, Windows 11, 20 seeds at once; 9,000 seeds in about 2.5 minutes, 2,470 replays in about 2.5.

Run from the repo root:

```
go run ./experiments/e1-find-and-replay -work <folder>
experiments/e1-find-and-replay/replay.sh <folder> 16
python3 experiments/e1-find-and-replay/plot.py
```
