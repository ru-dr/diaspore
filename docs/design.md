# Diaspore Design

Version 0.2, November 9, 2026.

The features in this document are fixed. How each piece works inside is decided during the build,
one checkpoint at a time, and recorded in the pull request for that checkpoint. A bigger decision
becomes an ADR in `docs/adr/`. Where a detail is left to a checkpoint, this document says so.

Vocabulary follows [`naming.md`](naming.md).

---

## 1. Goal

Make distributed bugs reproducible. Every source of randomness in a run comes from one seed, so a
failing run replays exactly, on any machine, as long as the florets follow the rules in section 12.

---

## 2. The pieces

- **Diaspore** is one Go binary. It owns time, the network, faults, client load, and randomness.
- **Florets** are separate programs, written in any language. They talk to Diaspore through JSON
  lines on stdin and stdout.
- **The capitulum** is the set of florets in one run, plus everything Diaspore tracks about them.
- **Checkers** read what clients asked and got back, and decide whether a rule was broken.
- **A pappus** is the replay file written when a checker fails.
- **The dandelion** runs many seeds in parallel, on one machine or across many.
- **A coordinator and its workers** spread a dandelion across machines (CP24). The coordinator hands
  out seed ranges and collects the failures. Each worker runs the seeds it is given.

---

## 3. The event model

A floret only ever reacts. Diaspore sends it one event, and it answers with exactly one reply.

Three kinds of event go in:

- **init** starts or restarts a floret. It carries the floret's identity, its peers, a seed for
  its own randomness, the current time, and any stored state.
- **message** delivers a message from another floret or from a client.
- **timer** tells the floret that a timer it set earlier has fired.

One kind of reply comes out: **done**. It can contain messages to send, timers to set, timers to
cancel, state to store, and log lines.

Every event carries the current virtual time. Florets never read a real clock.

The exact fields and layout become `PROTOCOL.md` in CP7. The starting draft is Appendix A of the
build guide.

---

## 4. Why lockstep

Diaspore sends one event to one floret, then waits for the reply before anything else happens.
Only one floret is ever running.

That is what keeps two runs of the same seed identical. Diaspore itself has nothing that can race,
and a floret that follows the rules in section 12 cannot race either, whatever language it is
written in.

The cost is speed, since every event is a round trip to another process. That cost is accepted
for v0.1, and measured as part of the scaling results.

---

## 5. Time and randomness

Time is virtual. It is a number Diaspore owns, and it jumps straight to the next event.

One seed decides every random choice: message delays, drops, crash times, the workload, and the
seed handed to each floret. How the master seed is split between those uses is decided in CP3.

---

## 6. Faults

The course version supports five faults:

| Fault | What happens |
|---|---|
| Delay | A message arrives later than usual |
| Drop | A message never arrives |
| Duplicate | A message arrives twice |
| Crash | A floret dies and later restarts |
| Partition | Some florets cannot reach others for a while |

A fault rule says three things: which messages, what goes wrong, and how often. Rules live in
`diaspore.yaml`.

Faults are building blocks. New behavior comes from combining rules. New building blocks can be
added in Go later.

Reordering needs no fault of its own: every message draws its own delay, so a later message can overtake an earlier one (ADR 0018).

Crashes and partitions are planned from the seed before the run starts. A message that crosses a partition is dropped, not held until it heals (ADR 0026).

---

## 7. Crashes and storage

A crash wipes a floret's memory. Anything it saved through `store` survives and is handed back
when it restarts.

What happens to messages and timers aimed at a crashed floret is decided in CP11.

---

## 8. Workload and history

Seeded virtual clients send key-value requests to the florets. The history records every request,
every reply, and when each happened. The request, reply, and history shapes are in ADR 0021.

A request that times out has an unknown outcome. The write may or may not have happened, and
checkers must treat it that way.

---

## 9. Checkers

| Checker | The rule |
|---|---|
| `acked-writes` | A write acknowledged to a client is never lost: every get that starts after the acknowledgement sees it or a newer write (ADR 0024) |
| `linearizability` | Every operation looks like it happened at one instant between its start and end, checked with Porcupine |

Checkers are chosen by name in `diaspore.yaml`.

---

## 10. Outputs of a run

| File | What it holds |
|---|---|
| `trace.jsonl` | Every event in the run. Its hash is the run's fingerprint. |
| `history.jsonl` | Every client request and result, with times |
| `*.pappus` | The seed, the full resolved config, a hash of each floret program, the protocol and Diaspore versions, the expected trace hash, and a failure summary |

A pappus stands alone. Anyone with the file and the same floret programs can replay the run.

---

## 11. Commands

| Command | What it does |
|---|---|
| `diaspore run --seed <n>` | One simulated run |
| `diaspore dandelion --seeds <range> --workers <n>` | Sweep many seeds in parallel |
| `diaspore replay <file.pappus>` | Reproduce a run and verify its trace hash |
| `diaspore check-determinism --seed <n>` | Run one seed twice and point to the first difference |
| `diaspore coordinator --seeds <range>` | Hand out a sweep's seeds to workers on other machines (ADR 0030) |
| `diaspore worker --coordinator <url>` | Join a coordinator's sweep and run its seeds |

A dandelion across machines is one coordinator and one `worker` command per machine, each from its
own checkout with the same config and florets. They talk JSON over HTTP (ADR 0030).

---

## 12. The determinism contract

**Florets must:**

1. Do work only inside the handler for the current event.
2. Never read the real clock.
3. Never open network connections.
4. Never use unseeded randomness.
5. Keep anything that must survive a crash in `store`.

**Diaspore's core must:**

- Never read the real clock.
- Never use global randomness.
- Never run goroutines inside the event loop. Goroutines are allowed only in the process driver,
  and in the dandelion: between separate seeds, and in the coordinator and workers.

Diaspore cannot stop a floret from breaking its rules, but it can catch it.
`check-determinism` runs a seed twice and compares the traces byte for byte. CI runs it on every
commit.

---

## 13. Scalability

The dandelion scales up and out. Each run stays single-threaded inside, and parallelism lives
between seeds.

- **Up:** many seeds in parallel across the CPU cores of one machine (CP20).
- **Out:** a coordinator hands out seed ranges to workers on other machines, collects the
  failures, and gives a dead worker's seeds to another worker (CP24). Re-running a seed is safe,
  because the same seed always gives the same run.

The report measures:

- Seeds per second against worker count, for 1, 2, 4, and 8 workers on one machine.
- Seeds per second against worker count across machines, and the cost of handing out work.
- Events per second within one run.
- Time spent waiting on floret processes.
- How the cost of a run grows with the number of florets.
- Where scaling stops: the coordinator, the network, or the lockstep round trip to each floret.

A few workers show a trend and a bottleneck. They do not prove internet scale, and the report does
not claim it.

---

## 14. The example system

- A replicated key-value floret in Go. It speaks the raw protocol with no SDK, and it has two planted
  bugs, picked with a flag, that show up only under unlucky timing: lost acked writes after a crash, and
  stale reads from a slow replica (ADR 0023).
- One small floret in a second language, to prove the protocol works outside Go.

---

## 15. Repository layout

Each entry shows the checkpoint that creates it.

```
diaspore/
├── README.md
├── PROTOCOL.md                      CP7
├── LICENSE                          CP0
├── go.mod                           CP0
├── .gitignore                       CP0
├── .goreleaser.yaml                 CP23
├── .github/workflows/
│   ├── ci.yml                       CP0, determinism check added in CP12
│   ├── pages.yml                    deploys the site
│   └── release.yml                  CP23
├── cmd/diaspore/
│   ├── main.go                      CP13, commands added by CP12 and CP19
│   ├── run.go                       CP13
│   ├── coordinator.go               CP24, the coordinator and worker commands
│   ├── mark.go                      seed banner for version and first run
│   ├── dandelion.go                 CP19
│   ├── replay.go                    CP19
│   └── determinism.go               CP12 (ADR 0025)
├── internal/
│   ├── sim/
│   │   ├── clock.go                 CP1
│   │   ├── event.go                 CP2, kinds added after CP7
│   │   ├── queue.go                 CP2
│   │   └── loop.go                  CP4
│   ├── vtime/vtime.go               CP1
│   ├── seed/seed.go                 CP3
│   ├── trace/trace.go               CP5
│   ├── network/network.go           CP6, and the CP14 message faults (ADR 0018)
│   ├── run/run.go                   CP13, runs one seed for every command (ADR 0019)
│   ├── metrics/                     CP25a times one run, CP25b a sweep (ADR 0015, ADR 0027)
│   ├── protocol/protocol.go         CP7
│   ├── floret/process.go            CP8
│   ├── lockstep/lockstep.go         CP9, the handler the loop calls
│   ├── capitulum/
│   │   ├── capitulum.go             CP9
│   │   ├── timers.go                CP10
│   │   └── storage.go               CP11
│   ├── config/config.go             CP13
│   ├── faults/faults.go             CP15, the seeded crash and partition schedule (ADR 0026)
│   ├── workload/
│   │   ├── clients.go               CP16 (ADR 0022)
│   │   └── history.go               CP16, formats in ADR 0021
│   ├── check/
│   │   ├── check.go                 CP18, the checker interface
│   │   ├── ackedwrites.go           CP18 (ADR 0024)
│   │   └── linearizable.go          CP21 (ADR 0032)
│   ├── pappus/pappus.go             CP19 (ADR 0028)
│   └── dandelion/
│       ├── sweep.go                 CP19, parallel in CP20 (ADR 0029)
│       ├── coordinator.go           CP24 (ADR 0030)
│       ├── worker.go                CP24
│       └── wire.go                  CP24, the messages between them
├── schema/
│   ├── event.schema.json            CP7
│   └── reply.schema.json            CP7
├── testdata/
│   ├── echo/                        CP8
│   ├── garbage/                     CP8, -mode silent is the CP9 hang floret
│   ├── ring/                        CP9
│   ├── counter/                     CP11
│   ├── kv/                          CP16, answers client requests for wiring tests
│   └── clock-reader/                CP12
├── examples/
│   ├── kv/
│   │   ├── main.go                  CP17 (ADR 0023)
│   │   └── diaspore.yaml            CP17
│   └── ring-js/                     CP22, JavaScript (ADR 0016)
├── experiments/                     E4 lockstep cost (CP25a), E5 scaling up (CP25b), REPORT.md
├── docs/
│   ├── build-guide.tex
│   ├── build-guide.pdf
│   ├── design.md
│   ├── plan.md
│   ├── naming.md
│   ├── brand-guide.md
│   ├── findings.md
│   └── adr/                         larger decisions, one file each
└── runs/                            run outputs, listed in .gitignore
```

Notes:

- Every `.go` file gets a matching `_test.go` file next to it.
- `internal/` keeps the core private. Other projects cannot import it.
- `testdata/` holds the small test florets. Go tooling skips it when building.
- `examples/kv` imports nothing from `internal/`, so it proves the raw protocol works on its own.
- The types and functions inside each file are designed during the checkpoints.
- Where the coordinator and worker start from the command line is decided in CP24.

---

## 16. Decided, and why

| Decision | Why |
|---|---|
| Core in Go, shipped as one binary | Runs on Linux, macOS, and Windows with nothing else to install |
| Florets are separate programs speaking JSON lines | Any language can take part |
| SDKs are optional, and there is no Python SDK | The protocol is the product. SDKs multiply work. |
| JSON rather than protobuf for v1 | Readable by eye and easy to write by hand. The encoding can change later. |
| YAML for configuration | Easy for people to write and review |
| Lockstep, one event at a time | The only way to keep runs exact across separate processes |
| A simulated network, not real TCP | Full control. Real TCP timing can never be replayed. |
| MIT license | Simple and permissive |
| The second floret is JavaScript (ADR 0016) | Node is on every CI runner, and the E4 experiment already measured a JavaScript floret |
| Every must-have ships. Only CP24 has a smaller fallback | The gates in the plan only drop bonus items, except that Gate 2 can shrink CP24 and keep dead-worker recovery |
| Dandelion across machines is a must-have (CP24) | One machine only shows scaling up. Scaling out is the part of Diaspore that is itself a distributed system. |
| Workers talk to the coordinator in JSON over `net/http` (ADR 0030) | Standard library only, one port, and readable with `curl`. `net/rpc` is frozen and Go-only. |
| Workers run on the team's laptops (ADR 0030) | Separate machines on one network count as scaling out; the report names the machines used |
| Install with `go install` or a release binary (ADR 0031) | `go install` needs nothing from us; GoReleaser binaries serve people without Go |

---

## 17. Product choices still open

None. The last three, how workers talk to the coordinator, where they run, and how people install
Diaspore, are decided in section 16 (ADRs 0030 and 0031).

---

## 18. Outside v0.1

**Bonus, in order, only if Milestone D lands early:** B2 an HTML timeline viewer, B3 a GitHub
Action, B4 an optional Go SDK, and B5 etcd's Raft library wrapped as a floret. The dandelion across
machines is no longer bonus. It moved into the must-haves as CP24.

**Not now:** a live production runtime, disk faults, clock skew, shrinking failing runs, and
binary encodings.

**Later failure classes.** These fit the building-block design, so they can come after the
course, from us or the community.

| Failure class | What it means | How Diaspore could inject it |
|---|---|---|
| Gray failure | A floret is degraded but still looks healthy | Create the conditions, like a slow floret, a flaky link, or a one-way partition, and let the checkers catch the damage |
| Response failure | A floret returns wrong values or makes an invalid state change | Change a reply in transit, or hand back corrupted stored state on restart |
| Byzantine failure | A floret lies, or tells different peers different things | Change a floret's messages differently for each recipient |

In every case the seed decides the change, so runs stay deterministic. Realistic Byzantine lies
need knowledge of the message format, so they suit community plugins. Tolerating Byzantine
faults, with signing and special quorums, is the tested system's job, not Diaspore's.

---

## 19. Limits

- Diaspore does not test existing services unchanged. Florets must follow the protocol.
- It does not prove a system correct. It finds bugs, and cannot show there are none.
- It does not model real TCP behavior, kernel scheduling, or disk timing.
- It cannot find bugs that come from concurrency inside one floret. Lockstep hands a floret one
  event at a time, and the protocol's rules forbid threads that change its output, so races
  between threads inside a node are out of scope. It finds bugs in how nodes interleave.

---

## 20. Related work

- **FoundationDB** and **TigerBeetle's VOPR**: whole-system simulation driven by one seed.
- **Jepsen's Maelstrom**: nodes as separate programs speaking JSON over stdin and stdout.
- **gosim** and **detsim** for Go, **turmoil** and **madsim** for Rust.
- **Antithesis**: a commercial platform for deterministic testing of any software.

Before publishing claims, check whether Maelstrom supports exact replay from a seed, and the
current features of gosim and detsim.
