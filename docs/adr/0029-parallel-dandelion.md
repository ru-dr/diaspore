# 0029. Parallel dandelion

## Status

Accepted, 2026-12-12

## Context

CP20 runs many seeds at once across the cores of one machine and measures how it scales. The build guide asks why parallelism lives between seeds and never inside one run, how many workers there are, how results are collected, how all workers stop at the first failure, and what is measured. E2 already ran a stand-in for this sweep (ADR 0027): 6,000 runs with 0 trace hash mismatches across worker counts, which the real dandelion must match.

## Decision

**Between seeds only.** One run is one lockstep loop, single-threaded by design (design.md section 12). Running seeds side by side changes nothing inside any run, because each has its own seed, florets, network, and trace. So parallel results equal serial results by construction, and the tests check it.

**Workers and hand-out.** `dandelion.Sweep` starts `-workers` goroutines, `runtime.NumCPU()` by default. Each takes the next seed from a shared counter under a mutex, runs it through `run.Seed`, and goes back for another, so a slow seed never holds up the rest. `diaspore dandelion` and the CP24 workers both use it.

**Results.** Failing seeds are collected under the same mutex and sorted by seed at the end, so the output does not depend on the number of workers or on which worker finished first. `OnSeed` gives a caller every seed's outcome, trace hash included, which is how the tests and E5 compare sweeps seed by seed.

**Stopping.** `-first` cancels a context after the first failure. Workers stop taking seeds; seeds already running finish, so their florets close cleanly. Ctrl-C does the same, and the sweep still writes what it found.

**Metrics.** Every seed adds a `metrics.SeedStat` (ADR 0027): wall time, events, floret wait through `metrics.Hook`, and `Failed`, which is `run.Result.Failed()` or a run error. The sweep writes `sweep.json` with seeds per second, events per second within a run, the floret-wait share, per-seed percentiles, and per-worker utilization.

**Measured.** `go run ./experiments/e5-scaling-up -engine dandelion` runs the E2 setup on the dandelion: seeds 1 to 500 at 1, 2, 4, and 8 workers, 3 sweeps each. On an AMD Ryzen AI 9 HX 370 (24 threads), 6,000 runs gave 0 hash mismatches, and 8 workers ran 4.0x the seeds per second of 1. The chart is in `experiments/e5-scaling-up/results/cp20/`. `-engine standin` still reproduces the E2 numbers.

## Consequences

The sweep needs no coordination beyond one counter, and the same function runs on one machine and inside each CP24 worker. Handing out one seed at a time costs one mutex per seed against runs of milliseconds, and the least busy worker stayed 99% busy, so hand-out does not limit scaling; E2 found the lockstep round trip does. With `-first`, which seeds ran depends on timing, so a `-first` sweep can find a different first failure at another worker count; without it, the result never depends on workers.
