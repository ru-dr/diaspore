# 0024. Acked-Writes Checker

## Status

Accepted, 2026-12-12 (proposed 2026-12-12). Merged in #49.

## Context

CP18 adds the first checker, so a run can fail when the system under test breaks a rule, not only when a floret breaks the protocol. design.md section 9 names it `acked-writes`: a write acknowledged to a client is never lost. The build guide asks three things first: the rule in one exact sentence, how unknown outcomes count, and whether to check once at the end or after every read.

"Lost" can mean two things. A write can be gone for good, which is a durability failure, or a read after the acknowledgement can miss it, which also covers stale reads. Jepsen-style checkers judge durability by reading every key once the system has settled. That needs a final-read phase in the workload, and it would pass a system that returns stale data during the run.

## Decision

The rule: **once a put is acknowledged, every get on that key that starts after the acknowledgement returns that put's value, or the value of a put that could have happened after it.**

So every read is checked, not only final ones, and stale reads count as violations. The checker reads the whole history once, after the run, from `internal/check`.

- A put P could have happened after an acked put W, and before a get G, when P did not fail, P is not before W, and G is not before P.
- One request is before another when it ended ok before the other started. A client's own requests are always in order, since it sends the next only after the last one finished, often at the same virtual time (ADR 0022). Requests from different clients at the same virtual time overlap, since the history does not say which came first.
- An `unknown` put may take effect at any time after it starts, so it is never before anything. Reading its value is allowed, and it is never required.
- A `fail` put never happened, so reading its value is a violation when the get had to see an acked put.
- Gets that did not end `ok` read nothing and are skipped. A get with no acked put before it passes whatever it read.
- The workload gives every put a different value, so the checker knows which put a get saw.

Every violation is reported, in history order. Each names the get and the latest acked put it missed:

```
get by c2 (req 44) of "k3" at 2291016 returned "c3-39", but put "c2-38" by c2 was acked at 1963606
```

`run.Seed` runs the checkers listed in the config after a run that finished, and puts their results in `Result.Checks`. `diaspore run` prints one line per checker, and the first five violations of a failed one, and exits 1 when any checker failed. `linearizability` is still refused as not built.

## Consequences

Both planted bugs in `examples/kv` (ADR 0023) fail this checker, and the correct floret passes under delays, drops, and duplicates. Writing the rule this way also caught a third bug in the floret, re-applying late duplicate puts, which is now fixed.

A lost write that no later get reads goes unnoticed, for example one overwritten first, or lost near the end of the run. A get that has no acked put before it is not checked at all, so a read of a value that was never written passes then. A final-read phase in the workload would close the first gap, and a linearizability checker would close both.
