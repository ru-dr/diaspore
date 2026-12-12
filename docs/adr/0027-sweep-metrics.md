# 0027. Sweep metrics

## Status

Accepted, 2026-12-12

## Context

CP25a (ADR 0015) times one run from outside the simulation. CP20 and CP24 must also measure sweeps: seeds per second against worker count, events per second per run, time spent waiting on floret processes, and, across machines, each worker's share and where scaling stops. CP20 and CP24 are not built yet, and the report needs scaling numbers before the deadline. So the sweep metrics need a seam that works now and that the dandelion can plug into later without changes.

## Decision

**`metrics.Sweep`** collects one `SeedStat` per seed: the seed, the worker that ran it, when it started, its wall time, its event count, its floret wait, and whether it failed. `Add` is safe from any goroutine, so every worker adds its own seeds. `Summary()` gives seeds per second (seeds over the time from the first start to the last end), events per second within runs (all events over all seed time), the floret-wait share of seed time, the per-seed wall time percentiles, the sorted failing seeds, and each worker's seed count, busy time, and utilization. It is written with the same `WriteJSON` as a run summary.

**Floret wait** is the time inside the lockstep handler. `run.Options.Wrap` takes a handler wrapper, and `metrics.Hook` gives one plus the recorder it fills, so a sweep times a real run without changing it. A test checks that a wrapped run has the same trace hash. The handler also includes the loop and capitulum (ADR 0015), so this slightly overstates the wait.

**Plugging in.** The CP20 dandelion, and a CP24 worker, add one line per seed: `rec.Add(metrics.SeedStat{...})`. Across machines, worker names carry the host, such as `host-b/w1`, and the coordinator merges the workers' stats into one `Sweep`.

**Mock and stand-in.** The unit tests feed `Sweep` hand-made seeds with exact times, so every number in the summary is checked exactly, and one test adds from eight goroutines under the race detector. `experiments/e5-scaling-up` is a stand-in sweep: N goroutines pull seeds from a channel and call `run.Seed`. It produces the scaling-up chart now, and it checks that every seed has the same trace hash at every worker count, which is the result CP20 must also match. It is an experiment, not the `dandelion` command.

## Consequences

The scaling-up numbers exist before CP20, and CP20 inherits a tested recorder instead of writing its own. The stand-in is the simplest possible scheduler, an unbuffered channel, so CP20's numbers may differ a little, and both can be compared. Seeds per second counts the time from the first seed's start to the last one's end, so a slow last seed lowers it, which is correct for a sweep a user waits on. Nothing in `metrics` feeds back into a run, so traces and hashes are unchanged.
