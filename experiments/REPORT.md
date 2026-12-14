# Diaspore: Experiments

*CS6650 Final Project, Part 3: Experiments · Rudra Patel, Aishwarya Rajmohan, Harikrishna Nagarajan*

Diaspore tests distributed systems by simulation. It runs each node of the system under test, a **floret**, as its own OS process. It controls every message, timer and crash, and hands the floret one event at a time (**lockstep**). A **seed** fixes every random choice, so the same seed always gives the same run, and the run's **trace hash** proves it. A **sweep** runs many seeds and checks each run's history with two checkers: `acked-writes` (an acknowledged write is never lost) and `linearizability`. A failing seed is saved as a `.pappus` file, which `diaspore replay` reruns. Seeds can also be spread across machines: a **coordinator** **leases** ranges of seeds to **workers**.

Each experiment's code and raw data are in its folder under `experiments/`, and each folder's README says how to rerun it.

| | Question | Folder |
|---|---|---|
| E1 | Does a sweep find the planted bugs, and does each failure replay? | `e1-find-and-replay` |
| E2 | How do seeds per second grow with workers on one machine? | `e5-scaling-up` (built before the final sweep command existed, with a stand-in sweep) |
| E3 | How do seeds per second grow across machines, and what does a dead worker cost? | `e3-scaling-out` |
| E4 | What does running one event at a time cost? | `e4-lockstep` |

The experiments ran on four different machines, named in each setup, so absolute speeds can't be compared between experiments.

---

## E1: Find and replay

**Purpose.** Show that Diaspore does its main job: a sweep finds each planted bug in our example key-value store (`examples/kv`), the correct version never fails, and every failing seed replays to the same trace hash.

**Tradeoff.** More faults should find bugs in fewer seeds, but each failure gets noisier and harder to read. Fewer faults give clean failures but need more seeds.

**Setup.** `examples/kv` as shipped: 3 nodes, 3 clients, 200 operations, 1-20 ms network delay, both checkers. Three versions: `flush` (the primary acknowledges a write before saving it), `stale-reads` (followers answer reads from their own copy), and `none`, the correct control. Six fault mixes, added on top of the base delay: none (*base*); *slow* (10% of messages delayed 50-150 ms); slow + 5% *drop*; slow + drop + 5% *duplicate*; *crash* (n1 crashes every 1-4 s and comes back after 0.1-1 s); and *all* of them. Seeds 1-500 for each version and mix, so 9,000 runs, then `diaspore replay` in a new process on every failure. Intel i7-13650HX, 16 GB, Windows 11.

**Limits of the experiment.** We planted both bugs ourselves, in a system we wrote, so this shows that the pipeline finds and replays bugs. It does not show how well it finds unknown ones. Each fault has one hand-picked value. One machine, not isolated from other work.

### Results

Failing seeds out of 500 (first failing seed in brackets). No run ended in a run error, such as a hung floret or a protocol error.

| Version | base | slow | slow+drop | slow+drop+dup | crash | all |
|---|---:|---:|---:|---:|---:|---:|
| flush | 0 | 0 | 0 | 0 | 62 (1) | 147 (2) |
| stale-reads | 176 (5) | 473 (1) | 479 (1) | 478 (1) | 185 (1) | 470 (1) |
| none | 0 | 0 | 0 | 0 | 0 | 0 |

![Share of seeds that fail, per bug and fault mix](e1-find-and-replay/results/e1-failure-rate.png)

**Checkers.** All 2,470 failures failed `linearizability`. 448 failed it alone, and none failed `acked-writes` alone. To measure noise, we count `acked-writes` violations per failing run. For stale reads, the mean is 1.0 under base and crash, and 2.6 to 3.4 once messages are slowed, with up to 14 in one run. **Replay:** all 2,470 failures replayed to the same trace hash.

### Analysis

- **More faults find bugs sooner but make each report longer.** Adding slow, drop and duplicate to the crash rule raises `flush` failures from 12% to 29% of seeds: one failure in every 3 seeds instead of every 8. For stale reads, the same extra faults raise the violations in one failing run from 1 to 3.4 on average.
- **The right fault matters more than the number of faults.** `flush` loses a write only if the primary crashes before saving it. Without crashes it passed all 2,000 seeds, even with slow, dropped and duplicated messages. A sweep without the triggering fault calls a buggy system correct, however many seeds it runs.
- **The correct version never failed.** It passed all 3,000 runs, so every failure meant a real bug.
- **`linearizability` catches bugs that `acked-writes` misses.** `acked-writes` checks each read on its own, so it misses reads that only fail together. For example, two reads on different followers return the values of two overlapping writes in an order no single history allows (stale-reads, seed 5). It also misses a value that was read but never acknowledged, and then lost in a crash (flush, crash, seed 15).
- **Conclusion.** With the right fault on, a sweep finds both bugs within the first 5 seeds, never raises a false alarm, and replays every failure exactly, so each one can be debugged.

**Limits of the analysis.** The first failing seed is one sample per cell; the failure rate is the better measure. We explained the linearizability-only failures by reading two examples by hand, not by sorting all 448.

---

## E2: Scaling up on one machine

**Purpose.** Measure seeds per second as more seeds run at once on one machine, find where scaling stops, and check that no seed's result depends on the number of workers.

**Tradeoff.** Parallelism against the cost of each seed. Every floret is an OS process, and every event is a round trip to one, so parallel seeds compete for cores and for the OS scheduler.

**Setup.** N goroutines take seeds from one channel and run each one through the full stack; each run stays single-threaded inside. The workload is the ring floret: 3 florets pass one message around for 200 hops, with 1-20 ms delay. Seeds 1-500 at 1, 2, 4 and 8 workers, 3 sweeps each (6,000 runs). Apple M4 Pro (8 performance and 4 efficiency cores), 24 GB.

**Limits of the experiment.** One machine and session. The ring does almost no work, so overhead is close to its worst case. It uses a stand-in sweep. The folder's README has a rerun on the final sweep command, on another machine.

### Results

| Workers | Seeds/s | Speedup | Efficiency | Seed p50 | Seed p99 |
|---:|---:|---:|---:|---:|---:|
| 1 | 98.3 | 1.0x | 100% | 10.1 ms | 11.1 ms |
| 2 | 167.0 | 1.7x | 85% | 11.9 ms | 13.0 ms |
| 4 | 243.6 | 2.5x | 62% | 16.3 ms | 18.9 ms |
| 8 | 282.1 | 2.9x | 36% | 28.1 ms | 43.9 ms |

Median of 3 sweeps. Every worker was busy 99-100% of every sweep, and about 89% of a seed's time was spent waiting on florets. **Determinism:** every seed gave the same trace hash at every worker count (0 mismatches in 6,000 runs).

![Seeds per second against workers](e5-scaling-up/results/e5-seeds-per-sec.png)

### Analysis

- **Parallel seeds help, but far less than linearly.** 8 workers give 2.9x, at 36% efficiency.
- **Handing out work is not the limit.** Workers are never idle. Each seed gets slower instead: its p50 grows from 10 to 28 ms.
- **Process startup is not the limit.** Starting 3 processes is about 7 of a seed's 10 ms. A check with 10x the hops per seed (2,000), where startup is a small share, scaled worse: 2.4x at 8 workers.
- **The limit is the lockstep round trip.** Each message wakes the floret and then wakes Diaspore again. With one seed, a message costs about 15 µs, the same as E4 measures. With 8 seeds at once it costs about 60 µs. Efficiency is already 62% at 4 workers, well within the 8 performance cores, so it is not only a lack of cores.
- **Conclusion.** Parallel sweeps are safe because results never change, and give about 3x on one machine. Beyond that, seeds compete for the scheduler, so more speed has to come from more machines (E3).

**Limits of the analysis.** The scheduler explanation fits the data but was not measured with OS tracing. The per-message costs are estimated from seed times. The rerun on another machine reached 4.0x at 8 workers, so the exact ceiling depends on the machine.

---

## E3: Scaling out across machines

**Purpose.** Measure seeds per second with workers on separate machines, and what a worker that dies partway through a sweep costs.

**Tradeoff.** Lease size. Big ranges mean fewer requests to the coordinator, but a dead worker loses more work, and at the end some workers sit idle while others finish their last big range. Small ranges lose little but cost more coordinator traffic.

**Setup.** `diaspore coordinator` and `diaspore worker` over the `examples/kv` sweep with its crash rule. Range sizes 1, 10 and 100, on a laptop (Ryzen AI 9 HX 370, 4 workers, seeds 1-5,000) and on an AWS t3.large (2 vCPUs, 2 workers, seeds 1-2,000).

**Limits of the experiment.** The two-machine run did not happen: our script never started the worker on the second cloud instance, and we ran out of time to fix it. Every number below comes from one machine. Worker death was tested on one laptop with two worker processes, not over a real network. Each row is a single sweep.

### Results

| Machine | Workers | Range | Seeds/s | Seed p50 | Lease handling p50 | Lease round trip p50 / p99 | Lowest worker busy |
|---|---:|---:|---:|---:|---:|---:|---:|
| laptop | 4 | 1 | 88.2 | 45 ms | 1.0 µs | 175 / 498 µs | 98.9% |
| laptop | 4 | 10 | 56.2 | 54 ms | 1.7 µs | 297 / 899 µs | 99.7% |
| laptop | 4 | 100 | 40.4 | 96 ms | 2.6 µs | 422 / 971 µs | 93.6% |
| t3.large | 2 | 1 | 15.4 | 128 ms | 1.7 µs | 257 / 862 µs | 99.4% |
| t3.large | 2 | 10 | 15.3 | 130 ms | 1.7 µs | 269 / 714 µs | 99.9% |

Every run had 0 reassigned ranges, 0 duplicate seeds and 0 hash mismatches. Both cloud sweeps (Amazon Linux) failed the same 272 seeds out of 2,000, in the same order, as a plain one-machine sweep on the laptop (Fedora).

![Seeds per second by range size](e3-scaling-out/results/e3-seeds-per-sec.png)

**A dead worker.** 3,000 seeds, two worker processes, one killed halfway. 6 ranges were reassigned, with 0 duplicate seeds and 0 mismatches. The sweep found the same 390 failing seeds as a one-machine sweep, with an identical `seed-1.pappus` file. (This run is older than the `linearizability` checker; with today's config 417 of the same seeds fail.)

### Analysis

- **Leases cost almost nothing at the range sizes we tested.** Handling a lease takes 1-3 µs, and a worker waits 0.2-0.4 ms for one. A seed takes 45 ms or more, so even at range 1 a lease is about 1% of a seed's time or less. On the t3.large, ranges 1 and 10 ran at the same speed.
- **Most of the laptop's gap between ranges comes from slower seeds.** Range 1 ran at 88 seeds/s and range 100 at 40, but the seeds themselves ran twice as slow in the range-100 sweep (p50 45 to 96 ms). Idle workers at the end explain about 6% at most (lowest busy share 93.6%), and leases even less. Range size does not explain the slower seeds. We suspect the laptop was throttling, but did not check.
- **A dead worker costs one lease timeout (10 s) and at most one range per dead worker thread**, and changes no result.
- **Determinism holds across machines and OSes**, so a sweep can be split anywhere, and any failing seed can be replayed on a developer's laptop.
- **Conclusion.** Small ranges win the tradeoff: they cost nothing measurable and lose the least when a worker dies. Seeds are independent and leases are cheap, so each added machine should add its own one-machine rate, but we did not measure this. A t3.large worker managed 7.7 seeds/s against 22 per laptop worker, so a few big machines beat many small ones.

**Limits of the analysis.** Without the two-machine run, scaling out is an extrapolation. Single runs on a laptop that slowed between sweeps cannot separate range size from machine state; repeated, interleaved runs would.

---

## E4: The cost of lockstep

**Purpose.** Measure the cost of handing each event to a floret and waiting for its reply, how it grows with the number of florets, and whether the floret's language matters.

**Tradeoff.** Determinism against speed. Lockstep makes every run replay exactly, and it also makes every event a round trip to another process.

**Setup.** A ring of N florets passes one message for 20,000 hops in total, through the loop, the lockstep handler, the process driver and JSON lines over pipes, but without the simulated network or trace hashing. N = 2 to 32, with a Go floret and an identical JavaScript (Node) floret, 3 repeats each. Apple M4 Pro, 24 GB, Go 1.27.1, Node 24.15.0.

**Limits of the experiment.** One machine, not isolated. The ring sends one message at a time and does almost no work, so this is the protocol's floor, not a realistic workload. The timing includes the loop and handler, not only the pipe.

### Results

Median of 3. Events/s includes startup; p50 and p99 are the time to handle one message.

| Florets | Go events/s | Go p50 / p99 µs | JS events/s | JS p50 / p99 µs |
|---:|---:|---:|---:|---:|
| 2 | 73,042 | 12.5 / 22.5 | 54,216 | 15.6 / 41.3 |
| 8 | 66,169 | 13.1 / 26.2 | 36,190 | 18.2 / 50.1 |
| 32 | 49,588 | 15.4 / 39.8 | 15,883 | 28.2 / 87.4 |

Startup per floret is about 2.3 ms for Go and 20 ms for JavaScript. **Warmup check:** at 32 florets with 20,000 hops each, the p50 is 14.9 µs for Go and 21.0 µs for JavaScript.

![Message latency p50 and p99](e4-lockstep/results/e4-latency.png)

### Analysis

- **Determinism costs about 12-15 µs per event in Go.** Even at 32 florets, Go handles about 50,000 events/s, so a million-event run takes about 20 s. That is slow next to running freely, but fast enough for sweeps of thousands of seeds.
- **The cost grows with the number of processes, even though only one runs at a time.** The Go p50 rises from 12.5 to 15.4 µs, and p99 nearly doubles. Warmup barely changes this (15.4 to 14.9 µs), so the growth comes from the process count: each hop wakes a different process, whose data has usually left the CPU cache by its turn.
- **For JavaScript, about half the extra cost is warmup.** Full warmup lowers its p50 from 28.2 to 21.0 µs. The rest grows faster with the number of processes than Go's does, which fits a Node process holding much more memory.
- **The language mostly changes startup.** At 32 florets, JavaScript spends more time starting processes (32 × 20 ms) than handling messages.
- **Conclusion.** The protocol behaves the same in both languages. The price of determinism is one round trip per event, and E2 shows that the same round trip limits scaling on one machine.

**Limits of the analysis.** The cache explanation fits the data but was not measured with hardware counters. A workload with many timers or messages in flight might cost more per event.

---

## Across the experiments

E4 puts the price of determinism at one round trip per event, 12-15 µs in Go. E2 shows that the same round trip stops one machine at about 3x. E3 shows the way past that limit: seeds are independent and leases cost microseconds, so a sweep can be split across workers, and different machines give identical results. E1 shows what the price buys: both planted bugs found within the first 5 seeds once the right fault is on, no false alarms in 3,000 runs, and all 2,470 failures replayed exactly. The open gap is the multi-machine run in E3.
