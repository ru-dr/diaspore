# Diaspore: Experiments

The source for the experiments PDF (rubric part 3, at most 5 pages). Each experiment gives its purpose, the tradeoff, and the limits; the results with charts; and an analysis. The code and raw data for each one are in its folder under `experiments/`.

The liftoff planned four experiments. E2 and E4 are done. E1 and E3 have their purpose and tradeoff filled in, plus what to run and what to report, for whoever runs them. Everything both need is now built: `diaspore dandelion` and `replay` (CP19, CP20) and `diaspore coordinator` and `worker` (CP24).

| ID | Question | Status | Folder |
|---|---|---|---|
| E1 | Does a sweep find the planted bugs, and does the replay match? | Ready to run | `experiments/e1-find-and-replay` (to create) |
| E2 | How do seeds per second grow with workers on one machine? | Done | `experiments/e5-scaling-up` |
| E3 | How do seeds per second grow across machines, and what does a dead worker cost? | Ready to run; needs 2 machines | `experiments/e3-scaling-out` (to create) |
| E4 | What does running one event at a time cost? | Done | `experiments/e4-lockstep` |

E2's folder is named `e5-scaling-up` because it was built before CP20 existed, with a stand-in sweep. It answers E2's question exactly.

---

## E1: Find and replay

> **To fill in.** Everything E1 needs is built. `diaspore dandelion -config examples/kv/diaspore.yaml -seeds 1-500` writes a `.pappus` per failing seed and `sweep.json`; `diaspore replay <file>` exits 0 when the trace hash matches. A first sweep of seeds 1 to 500 with the default config found the flush bug in 61 seeds, and the first `.pappus` replayed with the same hash three times in a row (ADR 0028). With `linearizability` added to the config, the same sweep finds 62. ADR 0032 has a ready comparison of the two checkers over 500 seeds per setup: linearizability never raises a false alarm, fails every run acked-writes fails, and finds 74 more failing seeds of the stale-reads bug.

### Purpose, tradeoff, limits

- **Purpose:** show that Diaspore does its main job. A sweep over seeds finds each planted bug in `examples/kv`, and each failing seed replays to the same trace hash.
- **Tradeoff:** more faults find bugs sooner, but the failures get noisier and harder to read. Fewer faults give clean failures, but you need more seeds to hit one.
- **Limits:** _(fill in: two known, planted bugs; one example system; the replay stand-in if CP19 isn't used)_

### What to run

- **Bugs:**
  - `-bug flush`, which needs a crash rule, since it loses acked writes when the leader crashes
  - `-bug stale-reads`, which needs slow messages
  - `-bug none` as the control, which should never fail
- **Fault mixes, light to heavy:** for example, delay only; delay and drop; delay, drop, duplicate, and crash. Keep the `acked-writes` checker on.
- **Per mix, record:**
  - the seeds until the first failure
  - the share of seeds that fail
  - the violations per failing run, as a measure of how noisy it is
- **Replay:** run `diaspore replay` on every `.pappus` and report the hash-match rate.
- `run.Result.Failed()` and `run.Result.Checks` give the checker result. `experiments/e5-scaling-up/main.go` is a working sweep harness to start from.

### Results

_(table: bug × fault mix → seeds to first failure, failure rate, violations per failure; replay match rate)_

_(chart: failure rate or seeds-to-first-failure against fault intensity, one line per bug)_

### Analysis

_(does more faulting find bugs sooner, and at what cost in noise? did every failing seed replay exactly? did the correct floret stay clean?)_

---

## E2: Scaling up on one machine

### Purpose, tradeoff, limits

- **Purpose:** measure how many seeds per second Diaspore runs as more seeds run at once on one machine, and find where it stops scaling. Also confirm that no seed's result depends on the number of workers.
- **Tradeoff:** running more seeds at once against what each one costs. Every floret is a separate OS process, and every event is a round trip to one of them, so parallel seeds compete for cores and for the scheduler.
- **Setup:**
  - N goroutines pull seeds from one channel. Each runs a seed through `run.Seed`, the real stack from end to end, so each run stays single-threaded inside.
  - The ring floret: 3 florets, 200 hops per seed, 1-20 ms network delay.
  - Seeds 1 to 500 at 1, 2, 4, and 8 workers, 3 sweeps each, so 6,000 runs.
  - Timed with the CP25b sweep metrics.
  - Apple M4 Pro, 8 performance and 4 efficiency cores, 24 GB.
- **Limits:**
  - one machine and one session, not isolated from other work
  - the ring floret does almost no work, so this is close to the worst case for overhead
  - a stand-in sweep rather than the CP20 dandelion
  - the wakeup explanation below fits the data but wasn't measured directly

### Results

| Workers | Seeds/s | Speedup | Efficiency | Seed p50 | Seed p99 |
|---:|---:|---:|---:|---:|---:|
| 1 | 98.3 | 1.0x | 100% | 10.1 ms | 11.1 ms |
| 2 | 167.0 | 1.7x | 85% | 11.9 ms | 13.0 ms |
| 4 | 243.6 | 2.5x | 62% | 16.3 ms | 18.9 ms |
| 8 | 282.1 | 2.9x | 36% | 28.1 ms | 43.9 ms |

Median of 3 sweeps. Every worker was busy 99 to 100% of every sweep. About 89% of each seed's time was spent inside the lockstep handler.

![Seeds per second against workers](e5-scaling-up/results/e5-seeds-per-sec.png)
![Efficiency and utilization against workers](e5-scaling-up/results/e5-efficiency.png)

**Startup check.** 10x the hops per seed (2,000), 100 seeds, 1 and 8 workers:

| 8 workers | Hops per seed | Speedup | Efficiency | Cost per message |
|---|---:|---:|---:|---:|
| Main run | 200 | 2.9x | 36% | |
| Startup check | 2,000 | 2.4x | 30% | about 15 µs at 1 worker, about 60 µs at 8 |

### Analysis

- **Determinism holds under parallelism.** Across 6,000 runs, every seed gave the same trace hash at every worker count, with 0 mismatches. Parallel sweeps are safe, and CP20 has to match this.
- **Throughput rises, but well short of linear.** 8 workers give 2.9x, at 36% efficiency.
- **Handing out work isn't the limit.** Workers are never idle. Instead, each seed gets slower: the p50 goes from 10 to 28 ms.
- **Process startup isn't the limit either.** The first guess was the 3 process starts per seed, about 7 of the 10 ms. But with startup made a small share, efficiency got worse, not better.
- **The limit is the lockstep round trip.**
  - Each message is two wakeups between processes, Diaspore to floret and back.
  - Alone, a message costs about 15 µs, the same as E4. With 8 seeds doing it at once, it costs about 60 µs, as they compete for the CPU and the scheduler.
  - Efficiency already falls to 62% at 4 workers, well inside the 8 performance cores, so it isn't only a lack of cores.
- **Conclusion:** on one machine, scaling stops at the lockstep round trip, the same cost E4 measures. Spreading seeds across machines (E3) avoids sharing one scheduler, so it should do better per worker.

---

## E3: Scaling out across machines

> **To fill in.** CP24 is built (ADR 0030). On one machine: `diaspore coordinator -seeds 1-5000 -config examples/kv/diaspore.yaml -range 10`. On every other machine, from a checkout with `examples/kv/kvnode` built: `diaspore worker -coordinator http://<host>:7070 -config examples/kv/diaspore.yaml -workers <n>`. The coordinator writes `sweep.json` and `coordinator.json`. A local trial with two worker processes, one killed halfway, ran 3,000 seeds with 6 ranges reassigned and the same 390 failing seeds as a one-machine sweep.

### Purpose, tradeoff, limits

- **Purpose:** measure seeds per second as workers on separate machines are added, and what it costs when a worker dies partway through a sweep.
- **Tradeoff:** big seed ranges mean fewer round trips to the coordinator, but a dead worker loses more work. Small ranges lose little when a worker dies, but the coordinator does more traffic.
- **Limits:** _(fill in: how many machines, what network, laptops or cloud)_

### What to run

- At least 2 machines and 4 workers, following Milestone D.
- Seeds per second against the number of machines, for one or two seed-range sizes.
- One run that kills a worker partway through. Record the recovery time and how many seeds were redone.
- **Range size and the long tail**, from the TA's feedback: across machines, seeds per second should be close to linear, so the interesting parts are the slow seeds at the end of a sweep and the range size. Run `-range 1`, `10`, and `100`, and compare the wall time, each worker's utilization in `sweep.json` (`by_worker`; low utilization means a worker sat idle while others finished slow ranges), and the lease cost in `coordinator.json` (`lease_handling`, `lease_rtt`, `leases`).
- Check that the set of failing seeds and their hashes match a one-machine sweep over the same range.

### Results

_(table and chart: seeds/s vs machines; recovery time and seeds redone vs range size)_

### Analysis

_(where does scaling out stop: the coordinator, the network, or the lockstep round trip on each machine? compare per-worker throughput with E2)_

---

## E4: The cost of lockstep

### Purpose, tradeoff, limits

- **Purpose:** measure what it costs to send every event to one floret and wait for its reply, how that cost grows with the number of florets, and whether the floret's language matters.
- **Tradeoff:** determinism against speed. Lockstep is what makes every run replay exactly, and it's also why every event is a round trip to another process.
- **Setup:**
  - A ring of N florets passes one message around for 20,000 hops in total, through the real stack (the loop, the lockstep handler, the process driver, and JSON lines over pipes).
  - N = 2, 4, 8, 16, and 32.
  - A Go floret and a JavaScript floret that behave the same.
  - 3 repeats each, so 30 runs.
  - Apple M4 Pro, 24 GB, Go 1.27.1, Node 24.15.0.
- **Limits:**
  - one machine, not isolated from other work
  - the ring sends one message at a time, so heavier workloads with many timers may behave differently
  - the timing includes the loop and handler, not just the pipe
  - the ring does almost no work, so this is close to the floor for the protocol's cost
  - the cache explanation below fits the data but wasn't measured with hardware counters

### Results

Median of 3 repeats. events/s includes startup; p50 and p99 are the time to handle one message.

| Florets | Go events/s | Go p50 µs | Go p99 µs | JS events/s | JS p50 µs | JS p99 µs |
|---:|---:|---:|---:|---:|---:|---:|
| 2 | 73,042 | 12.5 | 22.5 | 54,216 | 15.6 | 41.3 |
| 4 | 71,750 | 12.7 | 22.6 | 46,235 | 16.8 | 43.5 |
| 8 | 66,169 | 13.1 | 26.2 | 36,190 | 18.2 | 50.1 |
| 16 | 59,178 | 14.0 | 33.3 | 24,812 | 22.4 | 63.3 |
| 32 | 49,588 | 15.4 | 39.8 | 15,883 | 28.2 | 87.4 |

Startup per floret: about 2.3 ms for Go and about 20 ms for JavaScript.

![Messages per second against floret count](e4-lockstep/results/e4-throughput.png)
![Message latency p50 and p99](e4-lockstep/results/e4-latency.png)

**JIT check.** 32 florets with 20,000 hops each, so every process is fully warmed up:

| 32 florets | Hops per floret | Go p50 µs | JS p50 µs | Go events/s | JS events/s |
|---|---:|---:|---:|---:|---:|
| Main run | 625 | 15.4 | 28.2 | 49,588 | 15,883 |
| JIT check | 20,000 | 14.9 | 21.0 | 60,311 | 43,506 |
| 2 florets, for reference | 10,000 | 12.5 | 15.6 | 73,042 | 54,216 |

### Analysis

- **Lockstep is cheap per message.** About 12 to 15 µs for Go. Even at 32 florets, Go handles about 50k events/s, so a million-event test takes about 20 seconds. Determinism costs real speed, but not enough to make sweeps impractical.
- **The cost grows with the number of processes, even though only one runs at a time.** The Go p50 goes from 12.5 to 15.4 µs, and p99 roughly doubles. We expected it to stay flat.
- **For Go, the cause is the process count.** The JIT check barely moved it (15.4 to 14.9 µs). Each hop wakes a different process, and with 32 of them, each one's data has usually left the CPU cache by its turn.
- **For JavaScript, about half is JIT warmup.** With full warmup, its p50 fell from 28.2 to 21.0 µs, which recovers 7.2 of the 12.6 µs gap. The rest comes from the process count, and it's bigger than Go's, which fits a Node process carrying far more memory into the cache.
- **Startup dominates for JavaScript at scale.** At 32 florets, 32 starts × 20 ms is more than the time spent on messages. Go starts about 8x faster.
- **Conclusion:** the protocol works the same in both languages, and the language mainly affects startup and warmup. The per-message cost is the lockstep round trip, and E2 shows the same cost is what limits scaling up.

---

## Across the experiments

- _(fill in once E1 and E3 are done: one paragraph tying them together. E4 measures what determinism costs per event; E2 shows that cost limits one machine; E3 shows whether more machines get around it; E1 shows what the cost buys, a bug found and replayed exactly)_
