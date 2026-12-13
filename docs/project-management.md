# Project management

How Diaspore went from its first design to v0.1.0: how we broke the problem down, who built
what, how the design changed, and the problems we hit along the way. All three of us contributed throughout: code, reviews, experiments and docs.

---

## How we broke the problem down

We wrote the design before the code. [`design.md`](design.md), [`PROTOCOL.md`](../PROTOCOL.md)
and the [build guide](build/build-guide.pdf) started in September. The build guide splits the
system into **checkpoints** (CP0 to CP25), each sized for a few hours of one person, and each
with a goal, a "decide first" list, the tests to write first, and a done-when list.

- **Five phases**, each built on the one before: ground (CI), the deterministic core, real
  processes and the protocol, the first real bug, and the remaining must-haves.
- **Dependency waves.** [`checkpoint-order.md`](checkpoint-order.md) gives every checkpoint one
  owner and the checkpoints it waits on. Checkpoints in the same wave could run in parallel, and
  work could start early against an agreed interface.
- **Three lanes**, one per person, so each of us owned a connected part of the system.
- **Four milestones**, each one a result we could demo: A, the deterministic core; B, real
  processes in lockstep; C, the first bug found and replayed end to end; D, every must-have done.
- **Two gates** decided in advance what to cut if we fell behind. Gate 1 drops the bonus items.
  Gate 2 (December 6) shrinks the multi-machine sweep (CP24) but keeps dead-worker recovery.

## How we worked

- **GitHub Flow with a protected `main`** ([ADR 0002](adr/0002-github-flow-protect-main.md)): a
  branch and pull request per checkpoint, and CI on Linux, macOS and Windows (CP0).
- **An ADR for each significant decision.** 32 [architecture decision records](adr) keep the
  reasons for the design next to the code. Design disagreements were settled by the
  checkpoint's owner after hearing everyone, and written down in the ADR.
- **A weekly video sync** and a private team chat, as agreed in the team charter.
  [`plan.md`](plan.md) tracked every checkpoint, milestone and gate, and
  [`findings.md`](findings.md) records every failing seed and why it failed.

## Who worked on what

| Person | Lane | Checkpoints | Also |
|---|---|---|---|
| Rudra Patel | Core, config, sweep and scaling out | CP0 CI, CP1 virtual clock, CP3 seed streams, CP5 trace and hash, CP6 simulated network, CP13 config, CP14 message faults, CP19 `.pappus` and replay, CP20 parallel sweep, CP21 linearizability checker, CP23 docs and release, CP24 coordinator and workers | Design and build guide, website and architecture map; experiment E3 |
| Aishwarya Rajmohan | Protocol, process driver and observability | CP7 protocol spec, CP8 process driver, CP9 capitulum and lockstep handler, CP10 timers, CP11 storage, crash and restart, CP12 `check-determinism`, CP15 crash schedule and partitions, CP22 JavaScript floret, CP25a/b run and sweep metrics | Experiments E2 and E4; first draft of the experiments report |
| Harikrishna Nagarajan | Event loop, workload and checkers | CP2 event queue, CP4 main loop, CP16 workload and history, CP17 example key-value floret, CP18 acked-writes checker | Client and history formats; experiment E1; experiments report edits; findings F-001 and F-002 |

## How the work came together

| Wave | Checkpoints |
|---|---|
| 1 to 2 | CP1 clock, CP3 seeds, CP7 protocol, CP2 queue, CP8 process driver |
| 3 to 4 | CP4 main loop, CP5 trace, CP6 network, CP9 capitulum |
| 5 | CP10 timers, CP11 crash storage, CP12 check-determinism, CP13 config, CP22 second floret |
| 6 to 7 | CP14 faults, CP15 crash and partition, CP16 workload, CP17 kv floret, CP18 acked-writes, CP21 linearizability, CP25a run metrics |
| 8 to 9 | CP19 pappus and sweep, CP20 parallel sweep |
| 10 to 11 | CP24 coordinator and workers, CP25b sweep metrics, CP23 release |

The gates did their job: every must-have shipped, and v0.1.0 was released on December 13 with
binaries for Linux, macOS and Windows.

## How the design changed

- **The event queue holds simulator events, not protocol messages** ([ADR 0005](adr/0005-event-queue.md)).
  Queuing protocol types would have made the protocol package and the simulator import each
  other. The queue now holds its own event kinds, and the protocol JSON is built only when an
  event is delivered.
- **A second planted bug.** The first plan had one planted bug in the key-value store: it
  acknowledges a write before saving it. We added a second, stale reads from followers
  ([ADR 0023](adr/0023-example-kv-floret.md)), so the sweep had a bug that needs a different
  fault, and a different checker, to show up.
- **Linearizability proved its worth.** CP21 was planned as one of the checkpoints that could
  move if a wave ran late. It shipped
  ([ADR 0032](adr/0032-linearizability-checker.md)), and experiment E1 found 448 failing runs
  that only linearizability caught.
- **CP24 shrank under Gate 2, as planned.** The coordinator, workers and dead-worker recovery
  are built and tested, but the two-machine cloud run never started its second worker. It is
  reported as a limit in experiment E3.
- **The lockstep cost grew with the real stack.** Our first, preliminary E4 measured about
  8 µs per round trip for one bare floret. The final E4, through the loop, the lockstep handler
  and the process driver, measured 12 to 15 µs.

## Problems we hit

| Problem | What we did |
|---|---|
| **One stuck node could freeze everything.** Diaspore waits for each node to answer before moving on, so a node that never answers stops the whole run. | A timer outside the simulation stops the run after 10 seconds and reports the node as hung ([ADR 0010](adr/0010-floret-failures-and-crashes.md)). |
| **A node's last words could get lost.** If a node wrote its answer and exited right away, Go's standard pipe could be closed before we read the answer. | We open the pipe ourselves, so every answer is read before the pipe closes ([ADR 0011](adr/0011-floret-process-driver.md)). |
| **Cancelled timers could still go off.** A timer a node had cancelled, or set before it crashed, could still fire later. | Every timer gets a version number. When a timer goes off, it only counts if it is still the latest version ([ADR 0013](adr/0013-capitulum-applies-replies.md)). |
| **Big numbers broke in JavaScript.** JavaScript can't store whole numbers above 2^53 exactly, so a large seed sent to a JavaScript node could quietly change. | Every number Diaspore sends stays below that limit ([ADR 0009](adr/0009-protocol-numbers.md)). |
| **Our own example store had a real bug.** When the network delivered a message twice, the store could apply an old write again, on top of a newer one. Our checker caught it. | The store now remembers the last request it handled from each client and ignores older ones. It was the first bug Diaspore found that we had not planted. |
| **A planted bug refused to show up.** The stale-reads bug only appears when one copy of the data falls behind, and with only small network delays it never did. | We added a "slow network" fault that delays some messages longer, and the bug then appeared in most runs. |
| **The second cloud machine never joined the test.** | We reported it as a limit of experiment E3 instead of claiming a result we didn't have. |

## What we would do differently

- **Build a thin end-to-end path first.** Each piece was tested on its own, but bugs like the
  duplicate write only showed up once the whole stack ran.
  A stubbed run through every layer in the first weeks would have found them sooner.
- **Agree on shared formats before splitting the work.** The format of client requests and
  replies was settled late, and both the workload and the example store waited on it. Fixing
  the formats between lanes first lets each person build against them from day one.
- **Test the cloud setup early.** Our run script never started the worker on the second
  machine, and we found out too late to fix it. A trial run on two machines as soon as the
  coordinator worked would have made E3 a real scale-out result.
- **Repeat and interleave experiment runs.** Single sweeps run back to back could not tell
  range size apart from a slowing laptop.
