<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-dark.svg">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/banner.svg">
  <img src="docs/assets/banner.svg" alt="Diaspore" width="100%">
</picture>

**Seeds for failures.**

Deterministic simulation and failure search for distributed systems.

[![Go](https://shieldcn.dev/badge/Go-1.27.1-00ADD8.svg?logo=go&logoColor=white)](https://go.dev)
[![License](https://shieldcn.dev/badge/license-MIT-black.svg)](LICENSE)
[![Release](https://shieldcn.dev/badge/release-v0.1.0-green.svg)](https://github.com/ru-dr/diaspore/releases)

[Course submission](#course-submission) · [How it works](#how-it-works) · [CLI](#cli) · [Protocol](#the-protocol) · [Roadmap](#roadmap) · [Docs](#documentation)

</div>

---

Distributed systems fail on timing, and that timing differs on every run. A suite passes a
hundred times, fails once, passes again, and you never learn whether the defect was fixed or
merely avoided.

Diaspore pulls every source of that randomness into one place and drives it from a single seed.
Same seed, same execution, as long as the florets follow the rules below. A bug stops being an anecdote and becomes an address.

> **Status:** v0.1.0, released December 13, 2026. The deterministic core, floret protocol v1,
> the lockstep process driver with timers, storage, and crash and restart, the simulated network
> with delay, drop, duplicate, crash, and partition faults, the seeded workload and history, the
> acked-writes and linearizability checkers, the example key-value floret, `diaspore.yaml`, and
> every command: `run`, `dandelion` on one machine or across machines, `replay`, and
> `check-determinism` are built and tested. The [plan](docs/plan.md) shows how we got there.

---

## Course submission

Diaspore is our final project for CS 6650, Building Scalable Distributed Systems, at
Northeastern University (Fall 2026), built by Rudra Patel, Aishwarya Rajmohan, and Harikrishna
Nagarajan. All three of us contributed code, reviews, experiments, and docs throughout.

**Why we built it.** The worst bugs in distributed systems need a crash or a delayed message at
exactly the wrong moment. They show up once in hundreds of runs, can't be reproduced, and end
up as flaky tests or production incidents. Deterministic simulation fixes that, but today it
mostly lives inside large companies' own codebases, such as FoundationDB and TigerBeetle. We
wanted to build it ourselves, as an open tool any team can point at nodes in any language, and
to see the course's ideas up close: event ordering without a shared clock, partial failure,
and scaling work out across machines.

Every graded part, in this repository and in the ZIP on Canvas:

| Part | Where |
|---|---|
| **Code** | This repository. The history is in the [commits](https://github.com/ru-dr/diaspore/commits/main) and [pull requests](https://github.com/ru-dr/diaspore/pulls?q=is%3Apr); every decision is in [`docs/adr`](docs/adr). The experiment code is in [`experiments/`](experiments). |
| **Project management** | [`docs/project-management.md`](docs/project-management.md): how we broke the problem down, who worked on what, how the design changed, and the problems along the way. Tracking: [`docs/plan.md`](docs/plan.md) and [`docs/checkpoint-order.md`](docs/checkpoint-order.md). |
| **Experiments** | [`experiments/REPORT.pdf`](experiments/REPORT.pdf) (source: [`experiments/REPORT.md`](experiments/REPORT.md)). Code and raw data for each experiment are in its folder under [`experiments/`](experiments). |
| **Community engagement** | [Our Piazza post](https://piazza.com/class/mtjky38bxxi60o/post/1205), in the project folder: our experiments report, and the three projects closest to ours. |
| **Presentation slides** | [`docs/slides.pdf`](docs/slides.pdf) |

---

## Install

With Go 1.27 or newer:

```bash
go install github.com/ru-dr/diaspore/cmd/diaspore@latest
```

From v0.1.0 on, each [release](https://github.com/ru-dr/diaspore/releases) also has binaries for
Linux, macOS, and Windows, on amd64 and arm64. Unpack one and put `diaspore` on your `PATH`.

## Quickstart: find a bug and replay it

The example key-value store in [`examples/kv`](examples/kv) has a planted bug: the primary acks a
write before saving it, so a crash just after the ack loses the write. From a clone of this repo:

```bash
git clone https://github.com/ru-dr/diaspore && cd diaspore
(cd examples/kv && go build -o kvnode .)
diaspore dandelion -config examples/kv/diaspore.yaml -seeds 1-500
```

The sweep runs 500 seeds across your CPU cores in a few seconds. About one seed in eight loses an
acked write, and each one gets a `.pappus` file in `runs/dandelion-1-500/`. Replay one:

```bash
diaspore replay runs/dandelion-1-500/seed-1.pappus
```

It runs the same seed again, prints the same violation, and ends with `same trace: sha256 ...`:
the run happened exactly the same way. Every replay of that file gives the same hash.

---

## How it works

Diaspore is one Go binary. The system under test is a set of **florets**: separate programs
that Diaspore starts, feeds events to, and listens to. A floret can be written in any language
that can read and write lines of JSON.

Diaspore owns everything a floret would normally get from the outside world:

- **Time** is virtual. It advances only when Diaspore says so, so a two-minute scenario runs in
  a fraction of a second.
- **The network** is simulated. Every message passes through Diaspore, which decides when it
  arrives, or whether it arrives at all.
- **Faults** such as delays, drops, duplicates, crashes, and partitions come from rules in a
  config file.
- **Client load** comes from the same seeded scheduler, so the workload replays too.

All of it is driven by one seed. Diaspore sends one event to one floret, waits for its reply,
and only then moves on. Nothing races, so nothing can differ between two runs of a floret that follows the rules.

```
      diaspore.yaml + seed
               │
               ▼
   ┌───────────────────────────────┐
   │ Diaspore                      │
   │ virtual clock · event queue   │
   │ seeded faults · workload      │
   └───────┬───────────────▲───────┘
           │ one event     │ one reply
           ▼               │
   ┌───────────────────────────────┐
   │ floret: any program           │
   │ JSON lines on stdin / stdout  │
   └───────────────────────────────┘

   trace ──▶ history ──▶ checkers ──▶ .pappus on failure
```

Every run writes a trace of every event, fingerprinted with a hash. Checkers read the history
of what clients asked and got back, and flag any run that broke a rule.

---

## CLI

| Command | What it does | Status |
|---|---|---|
| `diaspore run --seed <n>` | Execute one simulated run under a given seed | built |
| `diaspore dandelion --seeds <range> --workers <n>` | Sweep many seeds in parallel and report the ones that broke a checker | built |
| `diaspore replay <file.pappus>` | Reproduce an identical run and verify its trace hash | built |
| `diaspore check-determinism --seed <n>` | Run one seed twice and point to the first line where the traces differ | built |
| `diaspore coordinator --seeds <range>` | Hand out a sweep's seed ranges to workers on other machines, and give a dead worker's ranges to another | built |
| `diaspore worker --coordinator <url>` | Join a coordinator's sweep from another machine | built |

A seed alone does not reproduce a run. The cluster size, workload, fault rules, floret programs,
and protocol version all participate. A `.pappus` file carries them together: the seed, the full
resolved config, a hash of each floret program, and the expected trace hash. Handing someone that
file hands them the entire failure.

---

## Configuration

A run is described by `diaspore.yaml`:

```yaml
version: 1
nodes:
  count: 3
  command: ./kvnode
workload:
  type: kv
  clients: 3
  ops: 200
faults:
  - fault: delay
    amount: 1ms-50ms
  - fault: drop
    chance: 0.02
  - fault: crash
    every: 5s-20s
    restart_after: 1s-3s
checkers:
  - acked-writes
run:
  duration: 120s
```

Faults are building blocks. Rules combine them by choosing which messages, what goes wrong,
and how often.

---

## The protocol

The protocol is the product. There is no required SDK. A floret reads one JSON event per line
on stdin and writes exactly one reply per line on stdout.

Three events go in: `init`, `message`, and `timer`. One reply comes out: `done`.

```json
{"type": "message", "time": 1250, "from": "n2", "body": {"op": "put", "key": "x", "value": 5}}
```

```json
{"type": "done", "send": [{"to": "n2", "body": {"op": "ack"}}], "set_timers": [{"id": "retry", "after": 500}]}
```

Every floret must follow five rules:

1. Do work only inside the handler for the current event.
2. Never read the real clock. Use the `time` field.
3. Never open network connections. Use `send`.
4. Never use unseeded randomness. Use the seed given in `init`.
5. Keep anything that must survive a crash in `store`.

A full spec with JSON Schema files will live in `PROTOCOL.md`.

---

## Determinism, and how it is protected

One stray clock read, one map iteration, or one unseeded random call, and replay breaks
silently. Silently is the whole problem.

`check-determinism` runs the same seed twice and diffs the traces byte for byte. CI runs it on
every commit. If that check goes red, nothing else in the repo can be trusted.

Diaspore cannot stop a floret written in another language from breaking the rules. It can only
catch it. Each language has its own traps, such as randomized hash ordering or unseedable random
functions. `PROTOCOL.md` lists the rules a floret must follow (section 6) and the known traps in
each language (section 10). When two runs differ, `check-determinism` names the floret that
replied differently to the same event and points to those rules.

---

## Roadmap

**v0.1, the course version**

- Deterministic core: event queue, virtual time, one seed, trace hash
- Protocol v1 with JSON Schema
- Lockstep process driver with a hang watchdog
- Timers, durable storage, crash and restart
- Faults: delay, drop, duplicate, crash, partition
- Seeded workload and client history
- Checkers: acknowledged writes are never lost, and linearizability via
  [Porcupine](https://github.com/anishathalye/porcupine)
- An example replicated key-value floret in Go, with two planted bugs: lost acked writes and stale reads
- One small floret in a second language
- `run`, `dandelion` across all CPU cores, `replay`, `check-determinism`
- `dandelion` across machines: a coordinator hands out seed ranges to workers, and survives a
  dead worker
- `.pappus` v1
- Scaling measurements for sweeps, on one machine and across machines

**Later**

- An HTML timeline viewer for traces
- A GitHub Action that fails a pull request and attaches the `.pappus` file
- An optional Go SDK
- etcd's Raft library, wrapped as a floret

**Not planned for now:** a live production runtime, disk faults, clock skew, shrinking failing
runs, and binary encodings.

---

## What Diaspore is not

- It does not test existing services unchanged. Florets must follow the protocol.
- It does not prove a system correct. It finds bugs; it cannot show there are none.
- It does not model real TCP behavior, kernel scheduling, or disk timing.
- It does not find bugs from concurrency inside one floret. Lockstep hands each floret one event
  at a time, so it finds bugs in how nodes interleave, not races between threads within a node.

---

## Prior art

The ideas are not new. Diaspore borrows whole-system simulation from a single seed from
[FoundationDB](https://apple.github.io/foundationdb/testing.html) and TigerBeetle's VOPR, and
the language-agnostic JSON protocol from Jepsen's
[Maelstrom](https://github.com/jepsen-io/maelstrom).

Related tools worth knowing: gosim and detsim for Go, turmoil and madsim for Rust, and
Antithesis as a commercial platform. Diaspore aims to be a small, open take on these ideas.

---

## Naming

Every term comes from *Taraxacum*, the dandelion. A capitulum holds florets, a pappus carries a
seed, and a dandelion scatters thousands at once. Structures get botanical names; actions get
plain verbs, so the commands read as English while the nouns carry the theme.

The full reference, including terms deliberately rejected, is in
[`docs/naming.md`](docs/naming.md).

---

## Documentation

| Document | What is in it |
|---|---|
| [`docs/design.md`](docs/design.md) | The pieces, the event model, the decisions, and why |
| [`PROTOCOL.md`](PROTOCOL.md) | The floret protocol v1: every event and reply, with examples |
| [`docs/plan.md`](docs/plan.md) | Schedule, checkpoint tracker, milestones, and gates |
| [`docs/project-management.md`](docs/project-management.md) | How we broke the problem down, who worked on what, and the problems along the way |
| [`docs/checkpoint-order.md`](docs/checkpoint-order.md) | Who owns each checkpoint and what it waits on |
| [`docs/findings.md`](docs/findings.md) | Seeds that broke checkers, and why |
| [`docs/adr`](docs/adr) | Architecture decision records, one decision each |
| [`experiments/REPORT.md`](experiments/REPORT.md) | Experiment write-ups: purpose, results, and analysis for each one ([PDF](experiments/REPORT.pdf)) |
| [`docs/build/build-guide.pdf`](docs/build/build-guide.pdf) | Every checkpoint, with its goal, tests, and done-when list |
| [`docs/naming.md`](docs/naming.md) | Naming reference, including terms deliberately rejected |
| [`docs/brand-guide.md`](docs/brand-guide.md) | Logo, color, gradient, and usage rules, with all brand assets |
| [Site](https://ru-dr.github.io/diaspore/) ([`site`](site)) | The Diaspore website: a one-page overview, built with Next.js |
| [Architecture](https://ru-dr.github.io/diaspore/architecture/) ([`site/app/architecture`](site/app/architecture)) | Architecture map of every component: inputs, outputs, connections, code, and examples |

---

## Development

```bash
go build ./cmd/diaspore
go test ./...
```

---

## License

MIT. See [LICENSE](LICENSE).

---

<div align="center">
<sub>Built for CS 6650 (Building Scalable Distributed Systems) at Northeastern University, Fall 2026, by a team of three.</sub>
</div>
