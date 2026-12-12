# E4: the cost of lockstep

How fast does the real loop run when every event goes to one floret and waits for its reply? And does the floret's language matter?

## Setup

- **The stack under test:** the real stack from end to end: `sim` loop, `lockstep` handler, `capitulum`, `floret` process driver, JSON Lines over pipes.
- **Workload:** a ring of N florets passing one message around for 20,000 hops in total. The message delay is a fixed 100 µs of virtual time, and the seed is 4217.
- **Florets:** `testdata/ring` (Go) and `examples/ring-js/ring.js` (JavaScript on Node), which behave the same way.
  - The 2026-12-09 runs used a copy of `ring.js` in this folder, from before the CP22 example existed. The two differed only in comments, so the results stand. The copy was removed afterwards.
- **Sizes:** N = 2, 4, 8, 16 and 32. Each size runs 3 times per language, 30 runs in all.
- **What's measured:** real time per handled event, recorded by `internal/metrics` outside the simulation (see ADR 0015).
- **Machine:** MacBook Pro, Apple M4 Pro, 24 GB RAM, Go 1.27.1 (darwin/arm64), Node v24.15.0. Run on 2026-12-09.

## How to run

From the repo root:

```bash
go run ./experiments/e4-lockstep
python3 experiments/e4-lockstep/plot.py
```

- `results/results.csv` gets one row per run.
- `results/runs/` gets one metrics JSON per run.
- The three PNG charts go in `results/`.

## Raw output (2026-12-09)

```
go   nodes= 2 rep=1     41965 events/s  message p50   12.2 us  p99   26.8 us  start  106.1 ms
go   nodes= 2 rep=2     73042 events/s  message p50   12.5 us  p99   22.5 us  start    2.5 ms
go   nodes= 2 rep=3     73729 events/s  message p50   12.5 us  p99   22.0 us  start    2.4 ms
go   nodes= 4 rep=1     72859 events/s  message p50   12.5 us  p99   22.6 us  start    2.4 ms
go   nodes= 4 rep=2     70531 events/s  message p50   12.8 us  p99   24.6 us  start    2.2 ms
go   nodes= 4 rep=3     71750 events/s  message p50   12.7 us  p99   21.9 us  start    2.3 ms
go   nodes= 8 rep=1     65221 events/s  message p50   13.4 us  p99   28.2 us  start    2.3 ms
go   nodes= 8 rep=2     66169 events/s  message p50   13.1 us  p99   26.2 us  start    2.4 ms
go   nodes= 8 rep=3     67285 events/s  message p50   13.0 us  p99   26.0 us  start    2.3 ms
go   nodes=16 rep=1     59178 events/s  message p50   14.0 us  p99   33.1 us  start    2.3 ms
go   nodes=16 rep=2     59469 events/s  message p50   13.9 us  p99   33.3 us  start    2.2 ms
go   nodes=16 rep=3     58790 events/s  message p50   14.0 us  p99   33.9 us  start    2.3 ms
go   nodes=32 rep=1     49588 events/s  message p50   15.4 us  p99   39.8 us  start    2.2 ms
go   nodes=32 rep=2     49664 events/s  message p50   15.4 us  p99   38.9 us  start    2.3 ms
go   nodes=32 rep=3     49357 events/s  message p50   15.5 us  p99   40.0 us  start    2.3 ms
node nodes= 2 rep=1     51632 events/s  message p50   16.2 us  p99   41.8 us  start   23.9 ms
node nodes= 2 rep=2     54216 events/s  message p50   15.6 us  p99   41.0 us  start   20.0 ms
node nodes= 2 rep=3     54675 events/s  message p50   15.5 us  p99   41.3 us  start   20.2 ms
node nodes= 4 rep=1     46298 events/s  message p50   16.8 us  p99   43.5 us  start   19.5 ms
node nodes= 4 rep=2     45920 events/s  message p50   16.8 us  p99   44.4 us  start   20.1 ms
node nodes= 4 rep=3     46235 events/s  message p50   16.8 us  p99   43.3 us  start   19.8 ms
node nodes= 8 rep=1     36247 events/s  message p50   18.1 us  p99   51.8 us  start   19.4 ms
node nodes= 8 rep=2     35988 events/s  message p50   18.4 us  p99   49.9 us  start   19.5 ms
node nodes= 8 rep=3     36190 events/s  message p50   18.2 us  p99   50.1 us  start   19.4 ms
node nodes=16 rep=1     24783 events/s  message p50   22.3 us  p99   63.3 us  start   19.9 ms
node nodes=16 rep=2     24917 events/s  message p50   22.4 us  p99   62.8 us  start   19.5 ms
node nodes=16 rep=3     24812 events/s  message p50   22.4 us  p99   68.0 us  start   19.6 ms
node nodes=32 rep=1     15761 events/s  message p50   28.5 us  p99   87.4 us  start   19.6 ms
node nodes=32 rep=2     15933 events/s  message p50   28.1 us  p99   88.8 us  start   19.5 ms
node nodes=32 rep=3     15883 events/s  message p50   28.2 us  p99   87.4 us  start   19.6 ms
```

## Results (median of 3 repeats)

| Florets | Go events/s | Go p50 µs | Go p99 µs | JS events/s | JS p50 µs | JS p99 µs |
|---:|---:|---:|---:|---:|---:|---:|
| 2 | 73,042 | 12.5 | 22.5 | 54,216 | 15.6 | 41.3 |
| 4 | 71,750 | 12.7 | 22.6 | 46,235 | 16.8 | 43.5 |
| 8 | 66,169 | 13.1 | 26.2 | 36,190 | 18.2 | 50.1 |
| 16 | 59,178 | 14.0 | 33.3 | 24,812 | 22.4 | 63.3 |
| 32 | 49,588 | 15.4 | 39.8 | 15,883 | 28.2 | 87.4 |

**Startup per floret:** about 2.3 ms for Go and about 20 ms for JavaScript, at every size.

**Charts** (from `plot.py`):

![Messages per second against floret count](results/e4-throughput.png)
![Message latency p50 and p99](results/e4-latency.png)
![Startup time per floret](results/e4-startup.png)

## Two kinds of throughput

- **events/s** in the table is all events divided by the wall time of the whole run, and that wall time includes starting every floret.
  - JavaScript at 32 florets: 32 starts × 20 ms = 0.64 s, more than the 0.56 s spent on the messages themselves.
  - Go at 32 florets: 32 × 2.3 ms = 0.07 s, a small share of the run.
- **Messages per second**, in the throughput chart, is 1 / the mean time to handle one message. It leaves startup out.
- Both are worth reporting. events/s is what a user waits for. Messages per second shows what lockstep itself costs.

## What we found

- **Throughput falls as florets are added.** We expected it to stay flat, because lockstep only ever runs one floret at a time.
  - **Overall events/s:**
    - Go drops 33%, from 73k to 49.6k.
    - JavaScript drops 71%, from 54k to 15.9k.
  - **Messages per second, with startup left out** (approximate, read off the chart):
    - Go goes from about 75k to 60k, roughly 20% down.
    - JavaScript goes from about 61k to 32k, roughly 48% down.
  - **So JavaScript's drop has two causes.** One is startup: at 32 florets it's more than half the wall time. The other is each message getting slower.
- **The per-message cost rises with ring size:**
  - Go p50 goes from 12.5 to 15.4 µs.
  - JavaScript p50 goes from 15.6 to 28.2 µs.
  - p99 roughly doubles for both.
- **The repeats agree closely.** Apart from one cold start, every repeat lands within about 3% of the others in its group, so the trend is real and not noise.
- **Go starts about 8x faster than JavaScript.** It takes 2.3 ms against about 20 ms, because Node has to load its runtime before it can answer `init`.
- **One cold start.** The very first Go run took 106 ms to start and had lower throughput. That was the first launch of a freshly built binary, and it never happened again. The charts use medians so it doesn't skew them.
- **In practice:** even at 32 florets, Go handles about 50k events/s, so a million-event test takes about 20 seconds.

## Why each message gets slower

The total number of hops is fixed at 20,000, so more florets means fewer messages for each one. At 32 florets, each handles only 625.

- **CPU caches:** each hop wakes a different process. The more processes there are, the colder each one's cache is when its turn comes. This would hurt both languages.
- **JIT warmup:** Node compiles its hot code while it runs. With fewer messages per process, more of them run before that code has been optimized. This would hurt JavaScript only.
- **What the main run suggested:** Go is compiled ahead of time and drops far less, which pointed to caches for Go and JIT warmup for JavaScript's extra drop. The check below shows the JIT accounts for about half of it.
- **The check:** run 32 florets with 20,000 hops each (640,000 in all), so every process gets a full warmup and startup becomes a tiny share of the run.
  - If the JavaScript p50 comes back toward its 2-floret value of 15.6 µs, the JIT explains most of it.
  - If Go stays near 15.4 µs, that part is caches, which more messages per process can't fix.

### Check result (2026-12-09, one repeat)

Command: `go run ./experiments/e4-lockstep -nodes 32 -hops 640000 -repeats 1 -out experiments/e4-lockstep/results/jit.csv -runs /tmp/e4jit`

```
go   nodes=32 rep=1     60311 events/s  message p50   14.9 us  p99   34.5 us  start   14.2 ms
node nodes=32 rep=1     43506 events/s  message p50   21.0 us  p99   45.0 us  start   19.8 ms
```

| 32 florets | Hops per floret | Go p50 µs | JS p50 µs | Go events/s | JS events/s |
|---|---:|---:|---:|---:|---:|
| Main run | 625 | 15.4 | 28.2 | 49,588 | 15,883 |
| JIT check | 20,000 | 14.9 | 21.0 | 60,311 | 43,506 |
| 2 florets (main run, for reference) | 10,000 | 12.5 | 15.6 | 73,042 | 54,216 |

- **JIT warmup explains about half of JavaScript's slowdown.**
  - With a full warmup, the p50 fell from 28.2 to 21.0 µs, which recovers 7.2 of the 12.6 µs gap to 2 florets.
  - The other 5.4 µs stays even when warm, so it comes from having 32 processes, not from warmup.
- **Go barely changed.** Its p50 went from 15.4 to 14.9 µs.
  - Go's slowdown is almost all from the process count, which fits the cache explanation: each hop wakes a different process, and with 32 of them, each one's data has usually left the CPU cache by its turn.
  - JavaScript's process-count cost (5.4 µs) is bigger than Go's (about 2.4 µs). That fits too, since a Node process carries far more memory, and so more to reload into cache, than a small Go binary.
- **events/s recovered for both** (JavaScript 15.9k to 43.5k), because 32 startups are now a small share of a much longer run.
- **The mean Go start of 14.2 ms is the cold start again.** Each `go run` builds the ring into a new temporary folder, and the first launch of a new binary is slow. Here that one slow launch is averaged over 32 starts.
- **Caveat:** this is one repeat on one machine. The cache explanation fits the data but wasn't measured directly, for example with hardware counters.

## Limits

- One machine, one run session, and the laptop wasn't isolated from other work.
- The ring sends one message at a time, so the queue never holds more than a few events. Workloads with many timers or broadcasts may behave differently.
- Real time is measured around the handler, so it includes the loop, the handler and the capitulum, not only the pipe.
- Message cost depends on the floret's own work. The ring does almost nothing, so these numbers are close to the floor for the protocol.

## Still to do

- [x] Generate the charts with `plot.py`, then link them here.
- [x] Run the JIT check and record the result above.
- [x] Fill in the machine details.
