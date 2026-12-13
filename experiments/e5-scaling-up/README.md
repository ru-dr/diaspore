# E5: scaling up on one machine

How many seeds per second does Diaspore run as more seeds run at once? Where does it stop scaling? And does any seed's result change with the number of workers?

## Setup

- **The sweep:** a stand-in for the CP20 dandelion. N goroutines pull seeds from one channel, and each runs a seed through `run.Seed`, the real stack from end to end. Parallelism is between seeds only; each run stays single-threaded inside.
- **Measured with:** the CP25b sweep metrics, `metrics.Sweep` (ADR 0027). Each seed records its wall time, events, and floret wait: the time inside the lockstep handler, timed through `run.Options.Wrap`.
- **Workload:** the Go ring, `testdata/ring`, 3 florets, 200 hops per seed, network delay 1ms-20ms.
- **Sizes:** seeds 1 to 500 at 1, 2, 4, and 8 workers, 3 sweeps each, so 6,000 runs.
- **Determinism check:** the first sweep records every seed's trace hash, and every later sweep compares against it.
- **Machine:** MacBook Pro, Apple M4 Pro with 8 performance and 4 efficiency cores, 24 GB RAM, Go 1.27.1 (darwin/arm64). Run on 2026-12-12.

## How to run

From the repo root:

```bash
go run ./experiments/e5-scaling-up
python3 experiments/e5-scaling-up/plot.py
```

- `results/results.csv` gets one row per sweep.
- `results/sweeps/` gets one `SweepSummary` JSON per sweep, with per-worker numbers.
- The two PNG charts go in `results/`.

## Raw output (2026-12-12)

```
workers= 1 rep=1     95.3 seeds/s  seed p50  10.07 ms  p99  11.59 ms  floret wait 92.1%  min util 1.00  hash mismatches 0
workers= 1 rep=2     98.3 seeds/s  seed p50  10.12 ms  p99  11.03 ms  floret wait 91.9%  min util 1.00  hash mismatches 0
workers= 1 rep=3     98.8 seeds/s  seed p50  10.07 ms  p99  11.12 ms  floret wait 91.9%  min util 1.00  hash mismatches 0
workers= 2 rep=1    167.4 seeds/s  seed p50  11.92 ms  p99  12.95 ms  floret wait 89.9%  min util 1.00  hash mismatches 0
workers= 2 rep=2    165.8 seeds/s  seed p50  12.00 ms  p99  13.61 ms  floret wait 89.9%  min util 1.00  hash mismatches 0
workers= 2 rep=3    167.0 seeds/s  seed p50  11.94 ms  p99  12.96 ms  floret wait 89.7%  min util 1.00  hash mismatches 0
workers= 4 rep=1    246.0 seeds/s  seed p50  16.06 ms  p99  19.30 ms  floret wait 88.9%  min util 1.00  hash mismatches 0
workers= 4 rep=2    242.9 seeds/s  seed p50  16.40 ms  p99  18.80 ms  floret wait 88.7%  min util 1.00  hash mismatches 0
workers= 4 rep=3    243.6 seeds/s  seed p50  16.26 ms  p99  18.91 ms  floret wait 88.8%  min util 0.99  hash mismatches 0
workers= 8 rep=1    283.1 seeds/s  seed p50  27.80 ms  p99  43.91 ms  floret wait 89.7%  min util 0.99  hash mismatches 0
workers= 8 rep=2    282.1 seeds/s  seed p50  28.10 ms  p99  38.96 ms  floret wait 89.2%  min util 0.99  hash mismatches 0
workers= 8 rep=3    271.8 seeds/s  seed p50  28.15 ms  p99  67.40 ms  floret wait 89.3%  min util 0.99  hash mismatches 0
```

## Results (median of 3 sweeps)

| Workers | Seeds/s | Speedup | Efficiency | Seed p50 | Seed p99 |
|---:|---:|---:|---:|---:|---:|
| 1 | 98.3 | 1.0x | 100% | 10.1 ms | 11.1 ms |
| 2 | 167.0 | 1.7x | 85% | 11.9 ms | 13.0 ms |
| 4 | 243.6 | 2.5x | 62% | 16.3 ms | 18.9 ms |
| 8 | 282.1 | 2.9x | 36% | 28.1 ms | 43.9 ms |

![Seeds per second against workers](results/e5-seeds-per-sec.png)
![Efficiency and utilization against workers](results/e5-efficiency.png)

## What we found

- **Every seed gave the same trace at every worker count.** 6,000 runs, 0 hash mismatches. This is the CP20 check, "results do not depend on the number of workers", passed before CP20 exists.
- **Throughput rises, but well short of linear.** 8 workers run 2.9x the seeds per second of 1, at 36% efficiency.
- **The workers are never idle.** The least busy worker was busy 99 to 100% of every sweep, so handing out seeds is not what limits it.
- **Each seed gets slower instead.** The seed p50 grows from 10 to 28 ms, and the share of seed time spent in the lockstep handler stays near 89%. The extra time is in talking to florets.

## Where it stops scaling

Each seed starts 3 processes, about 2.3 ms each (E4), so roughly 7 of its 10 ms is startup. The first guess was that starting processes does not scale across cores.

**The check:** 10 times the hops, so startup becomes a small share of each seed. If efficiency rises, startup was the limit.

Command: `go run ./experiments/e5-scaling-up -hops 2000 -seeds 100 -repeats 1 -workers 1,8 -out experiments/e5-scaling-up/results/startup-check.csv -runs /tmp/e5check`

```
workers= 1 rep=1     25.3 seeds/s  seed p50  37.34 ms  p99  39.63 ms  floret wait 97.0%  min util 1.00  hash mismatches 0
workers= 8 rep=1     60.7 seeds/s  seed p50 129.62 ms  p99 148.58 ms  floret wait 97.2%  min util 0.96  hash mismatches 0
```

| 8 workers | Hops per seed | Speedup | Efficiency | Cost per message |
|---|---:|---:|---:|---:|
| Main run | 200 | 2.9x | 36% | |
| Startup check | 2,000 | 2.4x | 30% | about 15 µs at 1 worker, about 60 µs at 8 |

- **Startup is not the limit.** With startup a small share, efficiency got worse, not better.
- **The lockstep round trip is.** At 1 worker a message costs about 15 µs, the same as E4. At 8 workers it costs about 60 µs. Each message is two wakeups between processes, Diaspore to floret and back, and 8 seeds doing that at once compete for the CPU and the OS scheduler.
- **This matches E4.** There, the cost per message rose as more processes took turns, even with only one running at a time. Here, 8 run at once, and the cost rises much more.
- **Core count is part of it, but not all.** 8 workers mean up to 16 threads that each wake for a few microseconds, more than the 8 performance cores. But efficiency already falls to 62% at 4 workers, well inside the core count.
- **In the build guide's terms:** on one machine, scaling stops at the lockstep round trip, not at handing out work or at the network.

## CP20: the same sweep on the real dandelion (2026-12-12)

`-engine dandelion`, now the default, runs `dandelion.Sweep` (ADR 0029) in place of the stand-in. Same setup, on a different machine: AMD Ryzen AI 9 HX 370, 12 cores and 24 threads, 14 GB RAM, Go 1.27.4 (linux/amd64).

Command: `go run ./experiments/e5-scaling-up -engine dandelion -out experiments/e5-scaling-up/results/cp20/results.csv -runs experiments/e5-scaling-up/results/cp20/sweeps`, then `python3 experiments/e5-scaling-up/plot.py experiments/e5-scaling-up/results/cp20`.

| Workers | Seeds/s | Speedup | Efficiency | Seed p50 | Seed p99 |
|---:|---:|---:|---:|---:|---:|
| 1 | 188.2 | 1.0x | 100% | 5.3 ms | 6.3 ms |
| 2 | 347.8 | 1.8x | 92% | 5.9 ms | 6.5 ms |
| 4 | 549.0 | 2.9x | 73% | 7.3 ms | 8.2 ms |
| 8 | 748.3 | 4.0x | 50% | 10.6 ms | 12.1 ms |

![Seeds per second against workers, CP20](results/cp20/e5-seeds-per-sec.png)

- **0 hash mismatches in 6,000 runs**, the same as the stand-in: the dandelion's results do not depend on the number of workers.
- The shape is the same: workers stay 99 to 100% busy, the floret-wait share stays near 90%, and each seed slows as more run at once. It scales better here than on the M4 Pro, likely because of more cores, but it is a different machine, so the two runs compare in shape only.

## Limits

- One machine, one session, and the laptop was not isolated from other work. The startup check is one sweep.
- The ring floret does almost no work, so the round trip is nearly all of each message. A floret with real work per event would scale better, because its CPU time would grow while the wakeup cost stays the same.
- The stand-in hands out one seed at a time over an unbuffered channel. CP20 may batch seeds, but since workers were never idle, that should not change the result.
- The wakeup explanation fits the data but was not measured directly, for example with scheduler traces.
- Scaling out across machines (CP24) avoids sharing one CPU, so it should do better per worker. That is not measured here.
