# Diaspore: Experiments

The source for the experiments PDF (rubric part 3, at most 5 pages). Each experiment gives its purpose, the tradeoff, and the limits; the results with charts; and an analysis. The code and raw data for each one are in its folder under `experiments/`.

The liftoff planned four experiments. All four are done; E3 ran on one machine at a time (see its limits).

| ID | Question | Status | Folder |
|---|---|---|---|
| E1 | Does a sweep find the planted bugs, and does the replay match? | Done | `experiments/e1-find-and-replay` |
| E2 | How do seeds per second grow with workers on one machine? | Done | `experiments/e5-scaling-up` |
| E3 | How do seeds per second grow across machines, and what does a dead worker cost? | Done on one machine; the two-machine run is a limit | `experiments/e3-scaling-out` |
| E4 | What does running one event at a time cost? | Done | `experiments/e4-lockstep` |

E2's folder is named `e5-scaling-up` because it was built before CP20 existed, with a stand-in sweep. It answers E2's question exactly.

---

## E1: Find and replay

Code and data: `experiments/e1-find-and-replay` (`main.go` runs the sweeps, `replay.sh` replays every failing seed, `plot.py` draws the charts).

### Purpose, tradeoff, limits

- **Purpose:** show that Diaspore does its main job. A sweep over seeds finds each planted bug in `examples/kv`, the correct floret never fails, and each failing seed replays to the same trace hash.
- **Tradeoff:** more faults find bugs sooner, but the failures get noisier and harder to read. Fewer faults give clean failures, but you need more seeds to hit one.
- **Setup:**
  - `examples/kv` as shipped: 3 nodes, 3 clients, 200 ops, 1-20 ms base delay, 60 s run, both checkers (`acked-writes` and `linearizability`).
  - 3 bugs: `flush` (the primary acks a write before saving it), `stale-reads` (followers answer reads from their own copy), and `none` as the control.
  - 6 fault mixes, light to heavy, on top of the base delay: base (nothing extra); slow (10% of messages delayed 50-150 ms); slow + drop (5%); slow + drop + duplicate (5%); crash (n1 every 1-4 s, back after 100 ms-1 s, the shipped config); and all of them together.
  - Seeds 1 to 500 per bug and mix, so 9,000 runs. Then `diaspore replay`, as a separate process, on every `.pappus`.
  - Intel Core i7-13650HX (14 cores), 16 GB, Windows 11, Go 1.27.1, 20 seeds at once.
- **Limits:**
  - two bugs we planted ourselves, in one example system we wrote, so this shows the pipeline finds and replays bugs, not how well it finds unknown ones
  - one value per fault, picked by hand
  - the first failing seed is a single sample per cell; the failure rate is the better measure
  - one machine, not isolated from other work

### Results

Failing seeds out of 500, with the first failing seed in brackets. No run ended in a run error (crashed or hung floret, protocol error).

| Bug | base | slow | slow+drop | slow+drop+dup | crash | all |
|---|---:|---:|---:|---:|---:|---:|
| flush | 0 | 0 | 0 | 0 | 62 (1) | 147 (2) |
| stale-reads | 176 (5) | 473 (1) | 479 (1) | 478 (1) | 185 (1) | 470 (1) |
| none | 0 | 0 | 0 | 0 | 0 | 0 |

![Share of seeds that fail, per bug and fault mix](e1-find-and-replay/results/e1-failure-rate.png)

Which checker caught each failing run, and `acked-writes` violations per failing run as a measure of noise:

| Bug, mix | Failed | acked-writes | linearizability | Linearizability only | Violations mean / max |
|---|---:|---:|---:|---:|---:|
| flush, crash | 62 | 61 | 62 | 1 | 2.2 / 7 |
| flush, all | 147 | 138 | 147 | 9 | 2.1 / 9 |
| stale-reads, base | 176 | 9 | 176 | 167 | 1.0 / 1 |
| stale-reads, slow | 473 | 420 | 473 | 53 | 2.6 / 10 |
| stale-reads, slow+drop | 479 | 465 | 479 | 14 | 3.4 / 11 |
| stale-reads, slow+drop+dup | 478 | 466 | 478 | 12 | 3.4 / 12 |
| stale-reads, crash | 185 | 7 | 185 | 178 | 1.0 / 1 |
| stale-reads, all | 470 | 456 | 470 | 14 | 3.4 / 14 |

![Failures caught by both checkers and by linearizability only](e1-find-and-replay/results/e1-checkers.png)

**Replay.** All 2,470 failing seeds replayed to the same trace hash, 100% in every cell.

### Analysis

- **A bug only shows up under the fault that triggers it.** `flush` loses a write only if the primary crashes before saving it: with no crashes it passed all 2,000 seeds, even with slow, dropped and duplicated messages. Stale reads need a follower to lag behind the primary, and the base delay alone is enough for 35% of seeds. A sweep without the right fault would call a buggy floret correct, so the fault mix matters as much as the number of seeds.
- **More faults find bugs sooner, at the cost of noise.** Adding slow, drop and duplicate to the crash rule raises `flush` failures from 12% to 29% of seeds, so a failure every 3 seeds instead of every 8. For stale reads, violations per failing run rise from 1.0 to 3.4, and up to 14 in one run.
- **The correct floret stayed clean.** 0 of 3,000 runs failed, under every mix and on both checkers, so a failure always meant a real bug.
- **Every failure replayed exactly.** 2,470 of 2,470, each in a fresh process. This is what makes a found bug debuggable.
- **Linearizability catches everything `acked-writes` does, and more.** No run failed `acked-writes` alone; 448 failed linearizability alone. `acked-writes` checks each read on its own, as designed (ADR 0024), so it misses two kinds:
  - Reads that disagree. Two acked puts overlap in time, so either may be the latest. Then two reads on different followers return different ones. Each read passes alone, but no single order explains both (stale-reads, seed 5, key `k3`).
  - A write that was read but never acked. A put times out, another client reads its value, then the crash loses it and later reads return the older value. `acked-writes` ignores unacked puts (flush, crash, seed 15, key `k2`).
- **It matches the earlier number.** The flush and crash cell gives 61 failing seeds on `acked-writes`, the same as ADR 0028; 62 with `linearizability` added.
- **Conclusion:** a sweep finds both planted bugs within the first few seeds once the right fault is on, never raises a false alarm, and every failure replays exactly. Linearizability is the stronger checker; `acked-writes` gives shorter, easier-to-read reports for the bugs it does catch.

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
  - a stand-in sweep rather than the CP20 dandelion; the rerun on the dandelion, on another machine, is in the folder's README (0 mismatches in 6,000 runs, 4.0x at 8 workers)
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

- **Determinism holds under parallelism.** Across 6,000 runs, every seed gave the same trace hash at every worker count, with 0 mismatches. Parallel sweeps are safe. The CP20 dandelion, rerun on another machine, matched this: 0 mismatches in 6,000 runs.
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

Code and data: `experiments/e3-scaling-out` (`coordinator.sh` starts a sweep, `plot.py` prints the table from every `results/*/coordinator.json` and `sweep.json`).

### Purpose, tradeoff, limits

- **Purpose:** measure seeds per second as workers on separate machines are added, and what it costs when a worker dies partway through a sweep.
- **Tradeoff:** big seed ranges mean fewer round trips to the coordinator, but a dead worker loses more work, and the last big ranges leave other workers idle. Small ranges lose little when a worker dies, but the coordinator does more traffic.
- **Limits:**
  - The two-machine cloud run did not happen. We launched two AWS t3.large instances (2 vCPUs, us-west-2), but our run script never started the worker on the second machine, and we ran out of time to fix it. Every cloud number below is one machine.
  - The cloud machines are slow: 15 seeds/s with 2 workers, against 88 seeds/s with 4 workers on the laptop.
  - Worker death and reassignment were tested on one laptop with two worker processes, not across a real network.
  - Every row is one sweep, not a median.

### Results

**Range size.** Seeds 1 to 5,000 on the laptop (Ryzen AI 9 HX 370) with 4 workers, and seeds 1 to 2,000 on one t3.large with 2 workers, run as coordinator and worker on the same machine:

| Machine | Workers | Range | Leases | Seeds/s | Lease handling p50 | Lease round trip p50 / p99 | Lowest worker utilization |
|---|---:|---:|---:|---:|---:|---:|---:|
| laptop | 4 | 1 | 5,000 | 88.2 | 1.0 µs | 175 / 498 µs | 98.9% |
| laptop | 4 | 10 | 500 | 56.2 | 1.7 µs | 297 / 899 µs | 99.7% |
| laptop | 4 | 100 | 50 | 40.4 | 2.6 µs | 422 / 971 µs | 93.6% |
| t3.large | 2 | 1 | 2,000 | 15.4 | 1.7 µs | 257 / 862 µs | 99.4% |
| t3.large | 2 | 10 | 200 | 15.3 | 1.7 µs | 269 / 714 µs | 99.9% |

0 ranges were reassigned, and there were 0 duplicate seeds and 0 hash mismatches in every run.

**Same answer everywhere.** Both cloud sweeps failed the same 272 seeds out of 2,000 as a plain `diaspore dandelion` sweep on the laptop, in the same order. So the coordinator gives the same result on a different OS (Amazon Linux 2023 and Fedora) and with a different number of workers.

**A dead worker.** Locally, with 3,000 seeds and two worker processes, one killed halfway: 6 ranges were reassigned, there were 0 duplicate seeds and 0 hash mismatches, and the sweep found the same 390 failing seeds, with an identical `seed-1.pappus`, as a one-machine sweep. This run predates the `linearizability` checker in the kv config; with today's config, seeds 1 to 3,000 fail 417. The cost is one lease (10 s) of waiting, plus redoing at most one range per killed worker thread.

### Analysis

- **The coordinator isn't the limit.** Handling a lease takes 1 to 3 µs, and a worker waits 0.2 to 0.4 ms for one. A seed takes about 45 ms on the laptop (p50 at range 1) and about 130 ms on a t3.large, so even at range 1 the lease costs under 3% of a seed. One coordinator could feed hundreds of workers.
- **Range 1 was fastest on the laptop.** With range 100, the lowest worker utilization dropped to 93.6%: near the end of the sweep, workers that had finished sat idle while others worked through their last 100 seeds. This is the long tail the TA asked about. Range 10 sat between the two, but by more than utilization explains, so part of the gap is likely noise between single runs (laptop thermals). On the t3.large, ranges 1 and 10 gave the same speed, because the seeds are so slow there that leases cost nothing.
- **Across machines.** Seeds are independent and a lease costs microseconds, so each machine should add its own one-machine rate, until the coordinator saturates. We expect that at thousands of leases per second, far above these runs. We did not measure this.
- **Per worker, the cloud is slow.** A t3.large worker runs about 7.7 seeds/s, against about 22 per worker on the laptop (88.2 seeds/s with 4 workers), on the same kv sweep. Each seed is three process starts plus thousands of lockstep round trips, and both cost more on a small burstable VM. More small machines therefore help less than fewer large ones.
- **Determinism holds across machines and OSes.** Identical failing seeds on Linux in the cloud and on the laptop mean a sweep can be split anywhere, and any failing seed can be replayed on a developer's machine.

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

Determinism has a price, and the four experiments measure the price and what it buys. E4 puts the price at one lockstep round trip per event, about 12 to 15 µs. E2 shows that the same round trip is what stops one machine from scaling: 8 workers give 2.9x. E3 shows the way around it: seeds are independent and a lease costs microseconds, so a sweep can be spread across workers and machines with the same failing seeds everywhere. E1 shows what the price buys: both planted bugs found within the first few seeds once the right fault is on, no false alarms in 3,000 runs of the correct floret, and all 2,470 failures replayed to the same trace hash.
